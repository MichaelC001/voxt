package main

import (
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// typeAtEnd types text at the end of the layer whose text area is titled
// title.
func typeAtEnd(t *testing.T, tt *ui.Tester, title, text string) {
	t.Helper()
	click(t, tt, "Prompt for "+title)
	tt.Key(ui.Ctrl, ui.KeyEnd)
	tt.Type(text)
	frames(tt)
}

func shownText(tt *ui.Tester) string {
	frames(tt)
	return strings.Join(tt.Texts(), "\n")
}

// TestPromptReadOnly: the prompt is to read, all of it, until Edit, and
// again after Done.
func TestPromptReadOnly(t *testing.T) {
	for _, feature := range hotkey.Features {
		a, tt := pageTester(t, "/"+feature)
		out, err := a.composedPreview(feature)
		if err != nil {
			t.Fatal(err)
		}
		if !has(tt, out.System) || !has(tt, out.User) {
			t.Errorf("%s: not the whole prompt: %q", feature, tt.Texts())
		}
		readOnly := func() {
			t.Helper()
			for _, l := range []string{"Prompt for Task", "Prompt for Role", "Insert {{APP_NAME}}", "Done"} {
				if _, ok := tt.Find(l); ok {
					t.Errorf("%s: %q while read-only", feature, l)
				}
			}
		}
		readOnly()
		click(t, tt, "Edit")
		for _, l := range out.Parts {
			_, ok := tt.Find("Prompt for " + layerTitle(feature, l))
			if ok != (l.Key != "") {
				t.Errorf("%s: %s editable %v", feature, l.Layer, ok)
			}
			if l.Key == "" && !has(tt, l.Text) { // the app's own shows between them
				t.Errorf("%s: no %s layer", feature, l.Layer)
			}
		}
		click(t, tt, "Done")
		readOnly()
		// Looking changes nothing.
		if f := featureOf(a.lib.settings.Get(), feature); f.Prompt != "" || f.Prompts != nil {
			t.Errorf("%s: saved %q %q", feature, f.Prompt, f.Prompts)
		}
	}
}

// TestPromptEditTask: an edit of the Task layer goes where custom prompts
// always went, and is saved when the field loses focus; a variable goes in
// at the caret; Reset brings the built-in text back (saved as "").
func TestPromptEditTask(t *testing.T) {
	a, tt := trTester(t)
	click(t, tt, "Edit")
	e := a.fui(hotkey.Transcribe).prompt(compose.LayerTask)
	def := compose.DefaultPrompt(compose.Transcribe, compose.LayerTask, compose.English)
	if e.text != def {
		t.Fatalf("editor %q", e.text)
	}
	if _, ok := tt.Find("Reset Task to default"); ok {
		t.Error("a reset for the built-in text")
	}
	typeAtEnd(t, tt, "Task", " Write numbers as digits in ")
	if !e.dirty {
		t.Fatal("not dirty after typing")
	}
	click(t, tt, "Insert {{USER_MAIN_LANGUAGE}}") // leaves the field: saved, then the variable at the caret
	f := a.lib.settings.Get().Features.Transcribe
	if want := def + " Write numbers as digits in {{USER_MAIN_LANGUAGE}}"; f.Prompt != want || f.Prompts != nil {
		t.Fatalf("prompt %q %q", f.Prompt, f.Prompts)
	}
	click(t, tt, "Done")
	if text := shownText(tt); !strings.Contains(text, "Write numbers as digits in English") || !strings.Contains(text, "Output: only the final text") {
		t.Errorf("read-only: %q", text)
	}
	click(t, tt, "Edit")
	click(t, tt, "Reset Task to default")
	if p := a.lib.settings.Get().Features.Transcribe.Prompt; p != "" || e.text != def {
		t.Fatalf("reset: %q %q", p, e.text)
	}
	// A change elsewhere shows; the built-in text follows the main language.
	a.updateSettings(func(s *settings.Settings) { s.Features.Transcribe.Prompt = "Be brief." })
	frames(tt)
	if e.text != "Be brief." {
		t.Errorf("not set from the settings: %q", e.text)
	}
	a.updateSettings(func(s *settings.Settings) { s.Features.Transcribe.Prompt, s.General.MainLanguage = "", "zh" })
	frames(tt)
	if e.text != compose.DefaultPrompt(compose.Transcribe, compose.LayerTask, compose.Chinese) {
		t.Errorf("main language: %q", e.text)
	}
}

// TestPromptEditLayers: every other editable layer is saved under its own
// key, resets on its own, and a variable goes to the one last focused.
func TestPromptEditLayers(t *testing.T) {
	a, tt := trTester(t)
	saved := func() map[string]string { return a.lib.settings.Get().Features.Transcribe.Prompts }
	click(t, tt, "Edit")
	typeAtEnd(t, tt, "Role", " Be careful.")
	typeAtEnd(t, tt, "Basic clean-up", " Keep fillers in ")
	click(t, tt, "Insert {{APP_NAME}}")
	def := func(key string) string { return compose.DefaultPrompt(compose.Transcribe, key, compose.English) }
	want := map[string]string{
		compose.LayerRole:    def(compose.LayerRole) + " Be careful.",
		compose.LayerCleanup: def(compose.LayerCleanup) + " Keep fillers in {{APP_NAME}}",
	}
	if got := saved(); !maps.Equal(got, want) {
		t.Fatalf("saved %q", got)
	}
	click(t, tt, "Reset Role to default")
	delete(want, compose.LayerRole)
	if got := saved(); !maps.Equal(got, want) {
		t.Fatalf("after the role's reset %q", got)
	}

	// Switched off, the layer goes from the prompt and keeps its text.
	clickSwitch(t, tt, "Basic clean-up")
	if _, ok := tt.Find("Prompt for Basic clean-up"); ok || strings.Contains(shownText(tt), "Keep fillers") || !maps.Equal(saved(), want) {
		t.Errorf("off: shown %v, saved %q", ok, saved())
	}
	// A variable no longer goes to it, but to the task.
	click(t, tt, "Insert {{APP_NAME}}")
	if p := a.lib.settings.Get().Features.Transcribe.Prompt; !maps.Equal(saved(), want) || p != def(compose.LayerTask)+"{{APP_NAME}}" {
		t.Errorf("a variable for a layer that is off: %q %q", saved(), p)
	}
	clickSwitch(t, tt, "Basic clean-up")
	if e := a.fui(hotkey.Transcribe).prompt(compose.LayerCleanup); e.text != want[compose.LayerCleanup] {
		t.Errorf("on again: %q", e.text)
	}

	// The Structure switch chooses which of the two is shown.
	if _, ok := tt.Find("Prompt for Format"); !ok {
		t.Error("no form layer")
	}
	clickSwitch(t, tt, "Structure")
	if _, ok := tt.Find("Prompt for Format"); ok {
		t.Error("the form layer with Structure on")
	}
	typeAtEnd(t, tt, "Structure", " No bullets.")
	click(t, tt, "Done")
	want[compose.LayerStructure] = def(compose.LayerStructure) + " No bullets."
	if got := saved(); !maps.Equal(got, want) || !strings.Contains(shownText(tt), "No bullets.") {
		t.Errorf("structure %q", got)
	}
}

// TestPromptBuiltinText: a text equal to the built-in one, in either
// language, or a blank one is saved as ""; a blank field stays blank to
// type in until it is left.
func TestPromptBuiltinText(t *testing.T) {
	a, tt := trTester(t)
	a.updateSettings(func(s *settings.Settings) {
		s.Features.Transcribe.Prompts = map[string]string{compose.LayerRole: "You are terse."}
	})
	click(t, tt, "Edit")
	e := a.fui(hotkey.Transcribe).prompt(compose.LayerRole)
	click(t, tt, "Prompt for Role")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	a.savePrompts() // the timer's
	frames(tt)
	if p := a.lib.settings.Get().Features.Transcribe.Prompts; p != nil || e.text != "" {
		t.Errorf("blank: saved %q, shown %q", p, e.text)
	}
	tt.Type(compose.DefaultPrompt(compose.Transcribe, compose.LayerRole, compose.Chinese) + " ")
	click(t, tt, "Done")
	if p := a.lib.settings.Get().Features.Transcribe.Prompts; p != nil {
		t.Errorf("the other language's: saved %q", p)
	}
	click(t, tt, "Edit")
	click(t, tt, "Prompt for Role")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	click(t, tt, "Prompt for Task") // left blank: the built-in text again
	if def := compose.DefaultPrompt(compose.Transcribe, compose.LayerRole, compose.English); e.text != def {
		t.Errorf("left blank: %q", e.text)
	}
}

// TestPromptNotLost: what was typed and not saved yet is saved on Done,
// when the page is left (which ends the editing), when the language
// changes under it and when VoxtMini quits.
func TestPromptNotLost(t *testing.T) {
	const typed = " Typed just now."
	for name, leave := range map[string]func(*testing.T, *app, *ui.Tester){
		"done": func(t *testing.T, _ *app, tt *ui.Tester) { click(t, tt, "Done") },
		"page": func(_ *testing.T, a *app, tt *ui.Tester) { a.navigate("/home"); frames(tt); a.navigate("/transcribe") },
		"main language": func(_ *testing.T, a *app, _ *ui.Tester) {
			a.updateSettings(func(s *settings.Settings) { s.General.MainLanguage = "zh" })
		},
		"app language": func(_ *testing.T, a *app, _ *ui.Tester) {
			a.updateSettings(func(s *settings.Settings) { s.General.Language = "zh-Hans" })
		},
		"quit": func(_ *testing.T, a *app, _ *ui.Tester) {
			a.settings.Update(t.Context(), a.takePrompts()) // as quit does
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, tt := trTester(t)
			click(t, tt, "Edit")
			typeAtEnd(t, tt, "Basic clean-up", typed)
			if a.lib.settings.Get().Features.Transcribe.Prompts != nil {
				t.Fatal("saved while typing")
			}
			leave(t, a, tt)
			frames(tt)
			want := compose.DefaultPrompt(compose.Transcribe, compose.LayerCleanup, compose.English) + typed
			if got := a.lib.settings.Get().Features.Transcribe.Prompts[compose.LayerCleanup]; got != want {
				t.Fatalf("saved %q", got)
			}
			u := a.fui(hotkey.Transcribe)
			if got := u.prompt(compose.LayerCleanup).text; got != want {
				t.Errorf("shown %q", got)
			}
			if (name == "done" || name == "page") && u.editing {
				t.Error("still editing")
			}
			if strings.HasSuffix(name, "language") && u.prompt(compose.LayerRole).text != compose.DefaultPrompt(compose.Transcribe, compose.LayerRole, compose.Chinese) {
				t.Errorf("the role did not follow the language: %q", u.prompt(compose.LayerRole).text)
			}
		})
	}
}

// TestPromptSelected: Rewrite's example has a selection: what the app adds
// after an edited layer shows as its own, not to edit.
func TestPromptSelected(t *testing.T) {
	const note = "The user selected text: your text takes its place."
	a, tt := pageTester(t, "/rewrite")
	click(t, tt, "Edit")
	if has(tt, note) {
		t.Error("the note before an edit")
	}
	typeAtEnd(t, tt, "Role", " Be bold.") // the note comes at the first key: the focus stays
	if !has(tt, note) || !strings.HasSuffix(a.fui(hotkey.Rewrite).prompt(compose.LayerRole).text, " Be bold.") {
		t.Errorf("after an edit: %q", a.fui(hotkey.Rewrite).prompt(compose.LayerRole).text)
	}
}

// TestPromptShots renders the feature pages with the prompt read-only,
// edited and with a customised layer, for looking at them:
//
//	VOXTMINI_SNAPSHOTS=/tmp/shots go test -run TestPromptShots ./app
func TestPromptShots(t *testing.T) {
	out := os.Getenv("VOXTMINI_SNAPSHOTS")
	if out == "" {
		t.Skip("set VOXTMINI_SNAPSHOTS to a directory")
	}
	os.MkdirAll(out, 0o755)
	for _, feature := range hotkey.Features {
		for theme, dark := range map[string]bool{"light": false, "dark": true} {
			a, tt := trTester(t)
			a.updateSettings(func(s *settings.Settings) { s.General.Language = "zh-Hans" })
			a.navigate("/" + feature)
			tt.SetDark(dark)
			readyModels(a)
			save := func(state string, h float32) {
				tt.Resize(windowWidth, h)
				frames(tt)
				f, err := os.Create(filepath.Join(out, "after-"+feature+"-"+state+"-"+theme+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				png.Encode(f, tt.Image())
			}
			save("read", 1150)
			a.fui(feature).editing = true
			a.bump()
			save("edit", 1900)
			a.updateSettings(func(s *settings.Settings) {
				setPrompt(featureSettings(s, feature), compose.LayerRole, "你是我的私人编辑，文字要短，语气自然。")
			})
			save("custom-edit", 1900)
			a.closePrompts()
			a.bump()
			save("custom-read", 1150)
		}
	}
}
