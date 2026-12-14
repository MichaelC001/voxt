package main

import (
	"os"
	"testing"

	"github.com/hehehai/VoxtMini/internal/helper/helpertest"
	"github.com/hehehai/VoxtMini/internal/llmrt"
	"github.com/hehehai/VoxtMini/internal/llmrt/llmrttest"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/omni/omnitest"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// Text-only sessions must not start or touch speech servers. Exercise the
// real openers with all three models installed and fake subprocesses.
func TestTextOnlyModelStarts(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind store.Kind
		text *session.TextInput
	}{
		{"Translate selection", store.KindTranslate, nil},
		{"Translate again", store.KindTranslate, &session.TextInput{Raw: "Hello"}},
		{"Rewrite again", store.KindRewrite, &session.TextInput{Raw: "Be polite", Selection: "send me the report"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(llmrt.DevEnv, "")
			log := fakeOmni(t, omnitest.Opts{})
			a := newSessionApp(t, helpertest.Opt("selection", "Hello"), func(s *settings.Settings) {
				s.Features.Translate.Target = "zh-Hans"
			}, realLocal{installed: []string{models.ASRFast, models.VADSilero, models.LLMFast}})
			self, _ := os.Executable()
			env := append(llmrttest.Env(llmrttest.Opt("reply", "您好。")), omnitest.EnvFake+"=")
			a.llmrt = llmrt.New(llmrt.Config{Bin: self, Env: env})
			_, err := a.mgr.Start(session.StartRequest{Kind: tc.kind, Text: tc.text, Target: helpertest.Apps["com.tinyspeck.slackmacgap"]})
			if err != nil {
				t.Fatal(err)
			}
			a.pump("the end", func() bool { return a.sess.State.Ended() })
			if s := a.sess; s.State != session.Done || s.Result != "您好。" || s.LLM.ID != models.LLMFast {
				t.Fatalf("end %s, result %q, language model %q, problem %+v", s.State, s.Result, s.LLM.ID, s.Problem)
			}
			if a.omniRT != nil {
				eventually(t, "the speech models", func() bool { return len(omnitest.Of(omnitest.Records(log), "launch")) == 2 })
			}
			starts := len(omnitest.Of(omnitest.Records(log), "launch"))
			t.Logf("speech server launches: %d, language process starts: %d", starts, a.llmrt.Status().Starts)
			if starts != 0 || a.omniRT != nil || a.sess.ASR.ID != "" || a.llmrt.Status().Starts != 1 {
				t.Errorf("expected only the language model, got ASR %q", a.sess.ASR.ID)
			}
		})
	}
}
