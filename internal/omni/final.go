package omni

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// loopback is the client of the servers: never through a proxy, no
// overall timeout (a Final takes as long as the audio needs; contexts and
// the stall watch bound it).
var loopback = &http.Client{Transport: &http.Transport{
	Proxy:               nil,
	MaxIdleConnsPerHost: 4,
	IdleConnTimeout:     30 * time.Second,
}}

// finalRequest is one request of a Final.
type finalRequest struct {
	kind        string // the server's (Spec.Kind): which fields it takes (servers.go)
	pcm         []byte // PCM16 mono at 16 kHz
	language    string // "" detects
	context     string
	maxTokens   int
	layout      string
	temperature float64
	session     string // realtime_session for the first and only live Final request
}

// finalResult is a request's answer.
type finalResult struct {
	text     string
	tokens   int    // generated
	language string // detected (or the hint), "" when none
	length   bool   // the budget ended it
}

// audioUpload borrows the PCM for the duration of the call. HTTP may
// still be writing the original body or a replay after Do returns (an
// early response or cancellation). Lock only while copying into HTTP's
// buffer, never over network I/O, so release needn't wait for the server.
type audioUpload struct {
	head, tail []byte
	mu         sync.Mutex
	pcm        *bytes.Reader
}

func (u *audioUpload) ReadAt(p []byte, off int64) (int, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.pcm == nil {
		return 0, io.ErrClosedPipe
	}
	return u.pcm.ReadAt(p, off)
}

func (u *audioUpload) open() (io.ReadCloser, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.pcm == nil {
		return nil, io.ErrClosedPipe
	}
	pcm := io.NewSectionReader(u, 0, u.pcm.Size())
	return io.NopCloser(io.MultiReader(bytes.NewReader(u.head), pcm, bytes.NewReader(u.tail))), nil
}

func (u *audioUpload) release() {
	u.mu.Lock()
	u.pcm = nil
	u.mu.Unlock()
}

// audioRequest places the server's fields before the WAV file. The caller
// must defer release before sending the request.
func (ep endpoint) audioRequest(ctx context.Context, path string, pcm []byte, fields [][2]string) (*http.Request, func(), error) {
	audio := asr.FileRequest{Audio: pcm, Format: "pcm", SampleRate: sampleRate}
	head, tail, ctype := audio.MultipartParts("audio.wav", "application/octet-stream", fields, nil)
	u := &audioUpload{head: head, tail: tail, pcm: bytes.NewReader(pcm)}
	body, _ := u.open() // not released yet
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.base()+path, body)
	if err != nil {
		return nil, nil, err
	}
	req.ContentLength = int64(len(head) + len(pcm) + len(tail))
	req.GetBody = u.open
	req.Header = ep.header()
	req.Header.Set("Content-Type", ctype)
	return req, u.release, nil
}

// transcribe sends one request on l's server and reads its event stream.
// A stream silent for stall (the server's heartbeat is every 250 ms) has
// hung the server: it is killed.
func transcribe(ctx context.Context, l *lease, r finalRequest, stall time.Duration) (finalResult, error) {
	ep := l.endpoint()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, release, err := ep.audioRequest(ctx, "/v1/audio/transcriptions", r.pcm, r.fields(ep.model))
	if err != nil {
		return finalResult{}, &asr.Error{Kind: asr.KindProtocol, Provider: Provider, Err: err}
	}
	defer release()
	if r.session != "" {
		req.GetBody = nil // do not replay a one-shot token on redirect or retry
	}
	var stalled atomic.Bool
	watch := time.AfterFunc(stall, func() { stalled.Store(true); cancel() })
	defer watch.Stop()
	resp, err := loopback.Do(req)
	if err != nil {
		return finalResult{}, stallOr(ctx, l, stalled.Load(), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		code, msg := asr.ErrorBody(raw)
		if r.session != "" { // the error may echo multipart fields
			code = strings.ReplaceAll(code, r.session, "[redacted]")
			msg = strings.ReplaceAll(msg, r.session, "[redacted]")
		}
		e := asr.HTTPError(Provider, resp.StatusCode, code, msg)
		if resp.StatusCode == http.StatusBadRequest {
			e.Kind = asr.KindProtocol
		}
		return finalResult{}, e
	}
	rd := bufio.NewReaderSize(resp.Body, 64<<10)
	var done *finalResult
	for {
		watch.Reset(stall)
		line, err := rd.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return finalResult{}, stallOr(ctx, l, stalled.Load(), err)
		}
		payload, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "data:")
		if !ok {
			continue // a heartbeat (":") or a blank line
		}
		payload = strings.TrimSpace(payload)
		if payload == "[DONE]" {
			break
		}
		res, err := parseEvent(payload)
		if err != nil {
			return finalResult{}, err
		}
		if res != nil {
			done = res
		}
	}
	if done == nil {
		return finalResult{}, &asr.Error{Kind: asr.KindServer, Provider: Provider, Detail: "the transcription ended before its result", Retryable: true}
	}
	return *done, nil
}

// parseEvent reads one server-sent event: the result for
// transcript.text.done, nil for others, an error for "error". Only the
// error's code is kept: messages may echo the request.
func parseEvent(payload string) (*finalResult, error) {
	var ev struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Metadata *struct {
			Tokens   *int    `json:"generated_token_count"`
			Language *string `json:"language"`
			Finish   string  `json:"finish_reason"`
		} `json:"generation_metadata"`
		Error *struct {
			Type string `json:"type"`
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(payload), &ev); err != nil || ev.Type == "" {
		return nil, &asr.Error{Kind: asr.KindProtocol, Provider: Provider, Detail: "an unreadable transcription event"}
	}
	switch ev.Type {
	case "transcript.text.done":
		r := &finalResult{text: ev.Text}
		if m := ev.Metadata; m != nil {
			if m.Tokens == nil || m.Finish == "" {
				return nil, &asr.Error{Kind: asr.KindProtocol, Provider: Provider, Detail: "the generation metadata is incomplete"}
			}
			r.tokens, r.length = *m.Tokens, m.Finish == "length"
			if m.Language != nil {
				r.language = *m.Language
			}
		}
		return r, nil
	case "error":
		code := "error"
		if ev.Error != nil && ev.Error.Code != "" {
			code = ev.Error.Code
		}
		return nil, &asr.Error{Kind: asr.KindServer, Provider: Provider, Code: code, Detail: "the transcription failed"}
	}
	return nil, nil
}

// stallOr is a transport error's *asr.Error, killing a stalled server.
func stallOr(ctx context.Context, l *lease, stalled bool, err error) error {
	if stalled {
		l.broken("no answer")
		return &asr.Error{Kind: asr.KindServer, Provider: Provider, Detail: "the local speech model stopped answering", Retryable: true, Err: err}
	}
	// A server that crashed breaks the connection a moment before its
	// exit is seen.
	if ctx.Err() == nil && l.p.wait(500*time.Millisecond) {
		return &asr.Error{Kind: asr.KindServer, Provider: Provider, Detail: fmt.Sprintf("the local speech model exited (%v)", l.p.exitErr), Retryable: true, Err: err}
	}
	return asr.NetError(ctx, Provider, err)
}
