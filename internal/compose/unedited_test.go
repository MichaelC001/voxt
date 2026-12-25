package compose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
)

// uneditedDigest is what TestUneditedRequests printed on d5949794,
// before the layers became the user's to edit. A deliberate change of the
// built-in templates changes it: the golden files show what changed.
const uneditedDigest = "b6156e258566c0bbabd02bd00bd7d73a011d43d9480c49fd256c61446e753684"

// TestUneditedRequests: with no layer edited, every request (each task,
// flag, main language, target, scene, glossary and conversation, and an
// edited Task layer) is byte for byte 0.1.1's.
func TestUneditedRequests(t *testing.T) {
	var large []Term
	for i := range GlossaryAllUpTo + 1 {
		large = append(large, Term{Term: fmt.Sprintf("Term%02d", i)})
	}
	scenes := []*Scene{nil, {AppName: "Slack", Prompt: "Casual in {{APP_NAME}}."}, {AppName: "Mail"}}
	glossaries := [][]Term{nil, sampleTerms, large}
	turns := [][]Turn{nil, {{Instruction: "a note", Selection: "s", Answer: Answer{Title: "T", Content: "c"}}}}
	sum, n := sha256.New(), 0
	for _, task := range []Task{Transcribe, Translate, Rewrite} {
		for mask := range 128 {
			on := func(bit int) bool { return mask>>bit&1 != 0 }
			for _, main := range []string{"en", "zh", "ja", ""} {
				for _, target := range []string{"en", "zh-Hans", "ja"} {
					if task != Translate && target != "en" {
						continue
					}
					for i := range len(scenes) * len(glossaries) {
						in := Input{Task: task, MainLanguage: main, TargetLanguage: target, Cleanup: on(0), Structure: on(1), Selected: on(2), Strict: on(3), Answer: on(4),
							Scene: scenes[i%len(scenes)], Glossary: glossaries[i/len(scenes)], Instruction: "um, shorter, {{APP_NAME}}"}
						if task != Rewrite || on(2) {
							in.Text = "um, Term07 and the aura link release"
						}
						if on(5) {
							in.OtherLanguages = []string{"zh", "ja"}
							in.Previous = turns[1]
						}
						if on(6) {
							in.TaskPrompt = "Write {{USER_MAIN_LANGUAGE}} for {{APP_NAME}}; keep {{UNKNOWN}}."
						}
						out, err := Build(in)
						if err != nil {
							t.Fatal(err)
						}
						json.NewEncoder(sum).Encode([]any{out.Messages(), out.Glossary, out.Language, out.Layers, out.Profile()})
						n++
					}
				}
			}
		}
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != uneditedDigest {
		t.Errorf("%d requests: digest %s, want %s", n, got, uneditedDigest)
	}
}
