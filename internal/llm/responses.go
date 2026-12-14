package llm

import "strings"

// minOutputTokens is OpenAI's smallest max_output_tokens (a lower value is
// refused; llm.Probe asks for 8).
const minOutputTokens = 16

// The Responses API takes system messages as instructions and the rest as
// input. It accepts neither stop sequences nor a seed.
func (r *httpTransport) responsesBody(b map[string]any, req Request, store bool) {
	system, input := r.splitMessages(req.Messages)
	b["input"], b["stream"] = input, req.OnDelta != nil
	if store {
		b["store"] = false
	}
	if instr := strings.TrimSpace(strings.Join(system, "\n\n")); instr != "" {
		b["instructions"] = instr
	}
	if req.MaxTokens > 0 {
		b["max_output_tokens"] = max(req.MaxTokens, minOutputTokens)
	}
	if searches(r.search, req) {
		b["tools"] = []any{map[string]any{"type": "web_search"}}
	}
}
