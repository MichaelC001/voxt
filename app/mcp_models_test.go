package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/mcp"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// TestMCPEditedPrompts: the MCP tools use the prompts as the user edited
// them on the feature pages, layer by layer.
func TestMCPEditedPrompts(t *testing.T) {
	a, _, _ := newTestApp(t)
	chat := &fakeChat{text: "ok"}
	a.local = withChat(&fakeLocal{ASRP: &fakeTranscriptions{text: "hello"}}, chat)
	a.updateSettings(func(s *settings.Settings) {
		for _, f := range hotkey.Features {
			for _, key := range compose.EditableLayers(featureTask(f)) {
				setPrompt(featureSettings(s, f), key, f+" "+key+".")
			}
		}
	})
	wav := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(wav, asr.WAV(make([]byte, 3200), asr.SampleRate), 0o600); err != nil {
		t.Fatal(err)
	}
	h := mcpHost{a}
	if _, err := h.TranscribeAudio(t.Context(), mcp.TranscribeRequest{AudioPath: wav, Cleanup: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.TranslateText(t.Context(), mcp.TranslateRequest{Text: "hello", TargetLanguage: "zh-Hans"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RewriteText(t.Context(), mcp.RewriteRequest{Text: "hello", Instruction: "shorter"}); err != nil {
		t.Fatal(err)
	}
	reqs := chat.requests()
	if len(reqs) != 3 {
		t.Fatalf("%d requests", len(reqs))
	}
	for i, want := range [][]string{
		{"transcribe role.", "transcribe cleanup.", "transcribe form.", "transcribe task."},
		{"translate role.", "translate task."}, // the text is a selection
		{"rewrite role.", "rewrite task."},     // the instruction is not dictated
	} {
		sys := reqs[i]["messages"].([]any)[0].(map[string]any)["content"].(string)
		for _, w := range want {
			if !strings.Contains(sys, w) {
				t.Errorf("request %d lacks %q: %s", i, w, sys)
			}
		}
	}
}
