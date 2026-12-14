package llm

import "strings"

// AnthropicVersion is the anthropic-version header sent.
const AnthropicVersion = "2023-06-01"

// DefaultMaxTokens is used where the API requires max_tokens (Anthropic)
// and the request leaves it 0.
const DefaultMaxTokens = 4096

func (a *httpTransport) anthropicBody(req Request) map[string]any {
	system, out := a.splitMessages(req.Messages)
	if len(out) == 0 || out[0].Role != User {
		out = append([]Message{{Role: User, Content: "(continue)"}}, out...)
	}
	maxTok := req.MaxTokens
	if maxTok <= 0 {
		maxTok = DefaultMaxTokens
	}
	b := map[string]any{"model": req.Model, "messages": out, "max_tokens": maxTok}
	if len(system) > 0 {
		b["system"] = strings.Join(system, "\n\n")
	}
	if req.Temperature != nil {
		b["temperature"] = min(*req.Temperature, 1)
	}
	if req.TopP != nil {
		b["top_p"] = *req.TopP
	}
	if len(req.Stop) > 0 {
		b["stop_sequences"] = req.Stop
	}
	if searches(a.search, req) {
		b["tools"] = []any{map[string]any{"type": "web_search_20250305", "name": "web_search", "max_uses": maxSearches}}
	}
	if req.OnDelta != nil {
		b["stream"] = true
	}
	return b
}

type anUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

func parseAnthropic(provider string, raw []byte) (Response, error) {
	var r struct {
		Model   string `json:"model"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string  `json:"stop_reason"`
		Usage      anUsage `json:"usage"`
	}
	if err := decodeReply(provider, raw, &r); err != nil {
		return Response{}, err
	}
	// The answer is the text after the last hosted tool block (web
	// search: server_tool_use, web_search_tool_result); the text before
	// it announces the search.
	var text strings.Builder
	for _, c := range r.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		} else if !strings.HasSuffix(c.Type, "thinking") {
			text.Reset()
		}
	}
	u := Usage{PromptTokens: r.Usage.InputTokens, CompletionTokens: r.Usage.OutputTokens}
	u.TotalTokens = u.PromptTokens + u.CompletionTokens
	return Response{Text: text.String(), Model: r.Model, FinishReason: normFinish(r.StopReason), Usage: u}, nil
}

func (s *replyStream) anthropicEvent(_ string, data []byte) error {
	var r struct {
		Type    string `json:"type"`
		Message struct {
			Model string  `json:"model"`
			Usage anUsage `json:"usage"`
		} `json:"message"`
		Delta struct {
			Type       string `json:"type"`
			Text       string `json:"text"`
			StopReason string `json:"stop_reason"`
		} `json:"delta"`
		ContentBlock struct {
			Type string `json:"type"`
		} `json:"content_block"`
		Usage *anUsage `json:"usage"`
		Error *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := decodeReply(s.Provider, data, &r); err != nil {
		return err
	}
	switch r.Type {
	case "message_start":
		s.Model = r.Message.Model
		s.Usage.PromptTokens = r.Message.Usage.InputTokens
		s.Usage.CompletionTokens = r.Message.Usage.OutputTokens
	case "content_block_start":
		// A hosted tool's block (web search): what came before it
		// announced the search, the answer follows (as parseAnthropic). Its
		// deltas are streamed already.
		if r.ContentBlock.Type != "" && r.ContentBlock.Type != "text" && !strings.HasSuffix(r.ContentBlock.Type, "thinking") {
			s.text.Reset()
		}
	case "content_block_delta":
		if r.Delta.Type == "text_delta" {
			s.delta(r.Delta.Text)
		}
	case "message_delta":
		if r.Delta.StopReason != "" {
			s.FinishReason = normFinish(r.Delta.StopReason)
		}
		if r.Usage != nil {
			s.Usage.CompletionTokens = r.Usage.OutputTokens
			if r.Usage.InputTokens > 0 {
				s.Usage.PromptTokens = r.Usage.InputTokens
			}
		}
	case "message_stop":
		s.done = true
		s.Usage.TotalTokens = s.Usage.PromptTokens + s.Usage.CompletionTokens
	case "error":
		status := 500
		detail := ""
		if r.Error != nil {
			detail = r.Error.Type + ": " + r.Error.Message
			switch r.Error.Type {
			case "overloaded_error":
				status = 529
			case "rate_limit_error":
				status = 429
			case "invalid_request_error":
				status = 400
			case "authentication_error":
				status = 401
			}
		}
		return HTTPError(s.Provider, s.Model, status, detail, 0)
	}
	return nil
}
