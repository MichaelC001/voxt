package llm

import (
	"encoding/json"
	"strings"
)

type oaUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func (u *oaUsage) usage() Usage {
	if u == nil {
		return Usage{}
	}
	t := u.TotalTokens
	if t == 0 {
		t = u.PromptTokens + u.CompletionTokens
	}
	return Usage{PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, TotalTokens: t}
}

func (o *httpTransport) completionsBody(b map[string]any, req Request, streamUsage bool) {
	msgs := req.Messages
	if msgs == nil {
		msgs = []Message{} // [] rather than null on the wire
	}
	b["messages"] = msgs
	if req.MaxTokens > 0 {
		f := o.preset.MaxTokensField
		if f == "" {
			f = "max_tokens"
		}
		b[f] = req.MaxTokens
	}
	if len(req.Stop) > 0 {
		b["stop"] = req.Stop
	}
	if req.Seed != nil {
		b["seed"] = *req.Seed
	}
	if searches(o.search, req) && o.preset.Search == SearchZhipu {
		b["tools"] = zhipuSearchTool()
	}
	if req.OnDelta != nil {
		b["stream"] = true
		if streamUsage {
			b["stream_options"] = map[string]any{"include_usage": true}
		}
	}
}

// mentionsExtra reports whether a rejection names one of p's ExtraBody
// keys (or thinking in general).
func mentionsExtra(p Preset, detail string) bool {
	if strings.Contains(detail, "thinking") || strings.Contains(detail, "reasoning") {
		return true
	}
	for k := range p.ExtraBody {
		if strings.Contains(detail, strings.ToLower(k)) {
			return true
		}
	}
	return false
}

type oaChoice struct {
	Message *struct {
		Content string `json:"content"`
		Refusal string `json:"refusal"`
	} `json:"message"`
	Delta struct {
		Content string `json:"content"`
	} `json:"delta"`
	FinishReason string `json:"finish_reason"`
}

type oaResponse struct {
	Model   string          `json:"model"`
	Choices []oaChoice      `json:"choices"`
	Usage   *oaUsage        `json:"usage"`
	Error   json.RawMessage `json:"error"`
}

func (r *oaResponse) decode(provider string, raw []byte) error {
	if err := decodeReply(provider, raw, r); err != nil {
		return err
	}
	if len(r.Error) > 0 && string(r.Error) != "null" {
		// Some servers answer 200 with an error body.
		return HTTPError(provider, r.Model, 500, errorDetail(raw), 0)
	}
	return nil
}

func parseCompletions(provider string, raw []byte) (Response, error) {
	var r oaResponse
	if err := r.decode(provider, raw); err != nil {
		return Response{}, err
	}
	if len(r.Choices) == 0 || r.Choices[0].Message == nil {
		return Response{}, newErr(CodeBadResponse, "provider", provider, "detail", "no choices")
	}
	c := r.Choices[0]
	out := Response{Model: r.Model, Usage: r.Usage.usage(), Text: c.Message.Content, FinishReason: normFinish(c.FinishReason)}
	if out.Text == "" && c.Message.Refusal != "" {
		out.FinishReason = FinishFilter
	}
	return out, nil
}

func (s *replyStream) completionsEvent(_ string, data []byte) error {
	var r oaResponse
	if err := r.decode(s.Provider, data); err != nil {
		return err
	}
	if r.Model != "" {
		s.Model = r.Model
	}
	if r.Usage != nil {
		s.Usage = r.Usage.usage()
	}
	for _, c := range r.Choices {
		s.delta(c.Delta.Content)
		if c.FinishReason != "" {
			s.FinishReason = normFinish(c.FinishReason)
		}
	}
	return nil
}
