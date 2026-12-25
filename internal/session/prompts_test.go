package session

import (
	"strings"
	"testing"

	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// TestEditedPrompts: the layers the user edited are in every request of
// a session, its warm-up too, which must share the system prompt with it.
func TestEditedPrompts(t *testing.T) {
	edited := func(f *settings.Feature, name string) {
		f.Prompts = map[string]string{compose.LayerRole: name + " role.", compose.LayerCleanup: name + " clean-up."}
	}
	for _, c := range []struct {
		kind      Kind
		selection string
		want      []string
		not       string
		warm      bool
	}{
		{store.KindTranscribe, "", []string{"T1 role.", "T1 clean-up."}, "Basic cleanup", true},
		{store.KindTranslate, "", []string{"T2 role.", "T2 clean-up."}, "Basic cleanup", true},
		{store.KindTranslate, "Good morning", []string{"T2 role.", "The user selected text"}, "T2 clean-up.", false},
		{store.KindRewrite, "Good morning", []string{"T3 role.", "T3 clean-up.", "the selected text changes only as the instruction asks"}, "Reading the instruction:", false},
	} {
		model := &prefillLLM{fakeLLM: &fakeLLM{text: "你好。"}}
		h := newHarness(t, &fakeFile{text: "hello aura link"}, model, func(cfg *Config, s *settings.Settings) {
			cfg.Select = &fakeSelector{text: c.selection}
			edited(&s.Features.Transcribe.Feature, "T1")
			edited(&s.Features.Translate.Feature, "T2")
			edited(&s.Features.Rewrite.Feature, "T3")
		})
		id, err := h.m.Start(StartRequest{Kind: c.kind, Target: slack})
		if err != nil {
			t.Fatal(err)
		}
		if c.kind == store.KindRewrite || c.selection == "" {
			h.speak(id, 5)
		}
		end := h.rec.wait(t)
		reqs := model.requests()
		if end.State != Done || len(reqs) == 0 {
			t.Fatalf("%s: end %+v", c.kind, end)
		}
		sys := reqs[0].Messages[0].Content
		for _, w := range c.want {
			if !strings.Contains(sys, w) {
				t.Errorf("%s %q lacks %q: %s", c.kind, c.selection, w, sys)
			}
		}
		if strings.Contains(sys, c.not) {
			t.Errorf("%s %q has %q", c.kind, c.selection, c.not)
		}
		if !strings.Contains(end.Profile, "custom") || strings.Contains(end.Profile, "role") {
			t.Errorf("%s: profile %q", c.kind, end.Profile)
		}
		model.mu.Lock()
		if c.warm != (len(model.prefills) == 1) || c.warm && model.prefills[0].Messages[0].Content != sys {
			t.Errorf("%s %q: warm-ups %+v", c.kind, c.selection, model.prefills)
		}
		model.mu.Unlock()
	}
}
