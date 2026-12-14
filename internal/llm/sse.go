package llm

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"strings"
	"time"
)

// replyStream accumulates one chat's text and metadata. Providers decide
// which event ends their stream and which text to include in the answer.
type replyStream struct {
	Response
	text    strings.Builder
	onDelta func(string)
	done    bool
}

func (s *replyStream) delta(text string) {
	if text != "" {
		s.text.WriteString(text)
		s.onDelta(text)
	}
}

func (t *httpTransport) readStream(ctx context.Context, body io.Reader, onDelta func(string), timeout time.Duration) (Response, error) {
	p := t.preset
	s := replyStream{Response: Response{Provider: p.ID}, onDelta: onDelta}
	handle := s.completionsEvent
	switch p.Transport {
	case TransportAnthropic:
		handle = s.anthropicEvent
	case TransportResponses:
		handle = s.responsesEvent
	}
	var parseErr error
	err := readSSE(body, func(name string, data []byte) bool {
		if p.Transport != TransportAnthropic && string(data) == "[DONE]" {
			// Responses requires a completed or incomplete event instead.
			s.done = p.Transport == TransportOpenAI
			return false
		}
		parseErr = handle(name, data)
		return parseErr == nil && !s.done
	})
	if parseErr != nil {
		return Response{}, parseErr
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return Response{}, ctxErr(ctx, p.ID, err, timeout)
	}
	if !s.done && !(p.Transport == TransportOpenAI && s.FinishReason != "") {
		e := newErr(CodeNetwork, "provider", p.ID, "detail", "stream ended early")
		e.Retryable = true
		return Response{}, e
	}
	s.Text = s.text.String()
	return s.Response, nil
}

// readSSE calls fn for every event in r until EOF, an error, or fn
// returning false. Lines are capped at 4 MiB. The data buffer is reused
// as soon as fn returns, so deltas need no intermediate strings.
func readSSE(r io.Reader, fn func(string, []byte) bool) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 4<<20)
	var name string
	var data []byte
	hasData := false
	flush := func() bool {
		if !hasData && name == "" {
			return true
		}
		ok := fn(name, data)
		name, hasData, data = "", false, data[:0]
		return ok
	}
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			if !flush() {
				return nil
			}
			continue
		}
		if line[0] == ':' {
			continue // comment / keep-alive (OpenRouter sends ": OPENROUTER PROCESSING")
		}
		field, value, _ := bytes.Cut(line, []byte(":"))
		value = bytes.TrimPrefix(value, []byte(" "))
		switch string(field) {
		case "event":
			name = string(value)
		case "data":
			if hasData {
				data = append(data, '\n')
			}
			data = append(data, value...)
			hasData = true
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	flush()
	return nil
}
