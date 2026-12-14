package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"
)

func (t *httpTransport) Info() BackendInfo {
	p := t.preset
	return BackendInfo{ID: p.ID, Transport: p.Transport, Local: p.Local, JSONMode: p.JSONMode, ThirdParty: !p.Local}
}

// Chat makes one attempt. The protocols differ in what goes on the wire,
// not in how the attempt is timed or how the answer reaches the caller.
func (t *httpTransport) Chat(ctx context.Context, req Request) (Response, error) {
	p := t.preset
	if req.Model == "" {
		req.Model = p.DefaultModel
	}
	if req.Model == "" {
		return Response{}, newErr(CodeConfig, "provider", p.ID, "field", "model")
	}
	start := time.Now()
	if req.Format == FormatJSON {
		req.Messages = withJSONInstruction(req.Messages, req.Schema, p.JSONMode != JSONSchemaMode)
	}
	var resp *http.Response
	var err error
	if p.Transport == TransportAnthropic {
		resp, err = t.send(ctx, http.MethodPost, p.BaseURL+"/messages", t.anthropicBody(req), req.Model, req.Timeout)
	} else {
		resp, err = t.sendOpenAI(ctx, req)
	}
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	var out Response
	if req.OnDelta != nil {
		out, err = t.readStream(ctx, resp.Body, req.OnDelta, req.Timeout)
	} else {
		out, err = t.readOne(ctx, resp.Body, req.Timeout)
	}
	if err != nil {
		return Response{}, err
	}
	if out.Model == "" {
		out.Model = req.Model
	}
	out.Provider = p.ID
	out.Latency = time.Since(start)
	if out.FinishReason == FinishFilter && out.Text == "" {
		return out, newErr(CodeFiltered, "provider", p.ID)
	}
	return out, nil
}

// sendOpenAI sends a chat-completions or Responses request. Relax only
// parameters the server rejects, once each: stream_options or store
// (older compatible servers), sampling (reasoning models that only allow
// the default) and the preset's ExtraBody (e.g. thinking overrides).
func (t *httpTransport) sendOpenAI(ctx context.Context, req Request) (*http.Response, error) {
	p := t.preset
	responses := p.Transport == TransportResponses
	url := p.BaseURL + "/chat/completions"
	if responses {
		url = p.BaseURL + "/responses"
	}
	store, streamUsage := responses, !responses && req.OnDelta != nil
	for {
		b := make(map[string]any, len(p.ExtraBody)+8)
		maps.Copy(b, p.ExtraBody)
		b["model"] = req.Model
		if req.Temperature != nil {
			b["temperature"] = *req.Temperature
		}
		if req.TopP != nil {
			b["top_p"] = *req.TopP
		}
		if req.Format == FormatJSON {
			setJSONFormat(b, req.Schema, p.JSONMode, responses)
		}
		if responses {
			t.responsesBody(b, req, store)
		} else {
			t.completionsBody(b, req, streamUsage)
		}
		resp, err := t.send(ctx, http.MethodPost, url, b, req.Model, req.Timeout)
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeBadRequest {
			return resp, err
		}
		detail := strings.ToLower(e.Params["detail"])
		switch {
		case streamUsage && strings.Contains(detail, "stream_options"):
			streamUsage = false
		case (req.Temperature != nil || req.TopP != nil) && (strings.Contains(detail, "temperature") || strings.Contains(detail, "top_p")):
			req.Temperature, req.TopP = nil, nil
		case store && strings.Contains(detail, "store"):
			store = false
		case len(p.ExtraBody) > 0 && mentionsExtra(p, detail):
			p.ExtraBody = nil
		default:
			return nil, err
		}
	}
}

// Responses and Anthropic take system messages separately. Only Anthropic
// wants alternating turns, including across an intervening system message.
func (t *httpTransport) splitMessages(msgs []Message) (system []string, turns []Message) {
	alternating := t.preset.Transport == TransportAnthropic
	turns = make([]Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == System {
			system = append(system, m.Content)
		} else if n := len(turns); alternating && n > 0 && turns[n-1].Role == m.Role {
			turns[n-1].Content += "\n\n" + m.Content
		} else {
			turns = append(turns, m)
		}
	}
	return system, turns
}

func setJSONFormat(b map[string]any, schema *Schema, mode JSONMode, responses bool) {
	if mode != JSONSchemaMode && mode != JSONObjectMode {
		return
	}
	format := map[string]any{"type": "json_object"}
	if mode == JSONSchemaMode && schema != nil {
		name := schema.Name
		if name == "" {
			name = "result"
		}
		details := map[string]any{"name": name, "schema": schema, "strict": false}
		format["type"] = "json_schema"
		if responses {
			maps.Copy(format, details)
		} else {
			format["json_schema"] = details
		}
	}
	if responses {
		b["text"] = map[string]any{"format": format}
	} else {
		b["response_format"] = format
	}
}

func (t *httpTransport) readOne(ctx context.Context, body io.Reader, timeout time.Duration) (Response, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxBody))
	if err != nil {
		return Response{}, ctxErr(ctx, t.preset.ID, err, timeout)
	}
	switch t.preset.Transport {
	case TransportAnthropic:
		return parseAnthropic(t.preset.ID, raw)
	case TransportResponses:
		return parseResponses(t.preset.ID, raw)
	default:
		return parseCompletions(t.preset.ID, raw)
	}
}

func decodeReply(provider string, raw []byte, out any) error {
	if err := json.Unmarshal(raw, out); err != nil {
		e := newErr(CodeBadResponse, "provider", provider, "detail", clip(string(raw), 200))
		e.Err = err
		return e
	}
	return nil
}
