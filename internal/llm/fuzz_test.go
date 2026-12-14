package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func FuzzExtractJSON(f *testing.F) {
	for _, s := range []string{`{"a":1}`, "```json\n[1]\n```", `x {"a":"}"} y`, "<think>{</think>{}", `[{"id":"1","text":"\"q\""}]`} {
		f.Add(s)
	}
	schema := Object(map[string]*Schema{"lines": Array(Object(map[string]*Schema{"id": String(), "text": String()}, "id", "text"))}, "lines")
	f.Fuzz(func(t *testing.T, s string) {
		raw := ExtractJSON(s)
		if raw != nil && !json.Valid(raw) {
			t.Fatalf("invalid JSON %q from %q", raw, s)
		}
		if raw != nil {
			_ = schema.Validate(raw)
		}
		want := StripThinking(s)
		var out strings.Builder
		tf := &thinkFilter{emit: func(d string) { out.WriteString(d) }}
		for i := 0; i < len(s); i += 3 {
			tf.write(s[i:min(i+3, len(s))])
		}
		tf.flush()
		if out.String() != want {
			t.Fatalf("streaming filter gave %q, want %q", out.String(), want)
		}
	})
}

func TestThinkingEverySplit(t *testing.T) {
	for _, tag := range thinkTags {
		s := " " + tag[0] + "thought <<</thi<chan<" + tag[1] + "\n \tanswer"
		for step := 1; step <= len(s); step++ {
			var out strings.Builder
			f := thinkFilter{emit: func(s string) { out.WriteString(s) }}
			for i := 0; i < len(s); i += step {
				f.write(s[i:min(i+step, len(s))])
			}
			f.flush()
			if out.String() != "answer" {
				t.Fatalf("%s in %d-byte chunks: %q", tag[0], step, out.String())
			}
		}
	}
}

func TestThinkingFragmentedPrefix(t *testing.T) {
	var out strings.Builder
	f := thinkFilter{emit: func(s string) { out.WriteString(s) }}
	const space = " \t\r\n"
	for _, rest := range []string{"<think>plan</think> answer", "<|channel>thought<channel|>日本語", "<thin", "<thing>literal", "中文", ""} {
		out.Reset()
		f.reset()
		for range 1024 {
			f.write(space)
		}
		for i := 0; i < len(rest); i++ {
			f.write(rest[i : i+1])
		}
		f.flush()
		if want := StripThinking(strings.Repeat(space, 1024) + rest); out.String() != want {
			t.Fatalf("%q: got %d bytes, want %d", rest, out.Len(), len(want))
		}
	}
}
