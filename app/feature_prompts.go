package main

// Translate's and Rewrite's own settings and every feature's prompt
// (feature_page.go): read-only, the whole of it, until Edit; then by
// layer, with a text area for each layer the user may change
// (compose.EditableLayers).

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// trySample is the input the prompt preview shows.
func trySample() string {
	return i18n.T("um so the meeting moves to Thursday at three, no, at four")
}

// ---- Translate and Rewrite ----

// translateSettings are Translate's own: the target language, the
// clean-up of speech, the card.
func (a *app) translateSettings() {
	c := ui.Current()
	t := curTheme(c)
	u := a.fui(hotkey.Translate)
	f := &a.prefs.Features.Translate
	opts := []string{i18n.T("Automatic: %s", uitext.TargetLanguageLabel(session.TranslateTarget(settings.Settings{General: a.prefs.General}, i18n.Locale(), "")))}
	for _, code := range compose.TargetLanguages {
		opts = append(opts, uitext.TargetLanguageLabel(code))
	}
	cur := opts[0]
	if j := slices.Index(compose.TargetLanguages, f.Target); j >= 0 {
		cur = opts[j+1]
	} else if f.Target != "" {
		cur = uitext.TargetLanguageLabel(f.Target)
		opts = append(opts, cur)
	}
	u.lang = cur // the settings say; a choice saves at once
	settingRow("tl-target", i18n.T("Translate into"),
		i18n.T("Automatic: English, or Chinese when your main language is English."), func() {
			langSig := bindSig(a, &u.lang)
			uiSelect(langSig, opts).Key("tl-target-sel").Label(i18n.T("Target language")).Style(style.Width(px(t, 260)), style.Shrink(1), style.MinWidth(px(t, 160))).OnChange(func() {
				v := langSig.Get()
				u.lang = v
				code := ""
				if j := slices.Index(opts, v); j > 0 && j <= len(compose.TargetLanguages) {
					code = compose.TargetLanguages[j-1]
				}
				a.updateSettings(func(s *settings.Settings) { s.Features.Translate.Target = code })
			})
		})
	a.featureSwitch("tl-cleanup", i18n.T("Basic clean-up"),
		i18n.T("Cleans up speech before translating. Selected text is translated as it is."), false,
		func(f *settings.Features) *bool { return &f.Translate.Cleanup })
	a.featureSwitch("tl-card", i18n.T("Show the result in a card"),
		i18n.T("Text selected where it cannot be edited, such as a web page, always shows in the card."), false,
		func(f *settings.Features) *bool { return &f.Translate.ShowCard })
}

// rewriteSettings are Rewrite's own: the instruction's clean-up. Every
// answer shows in the answer card (Voxt's), nothing to choose there.
func (a *app) rewriteSettings() {
	a.featureSwitch("rw-cleanup", i18n.T("Clean up the instruction"),
		i18n.T("Only your spoken instruction; the selected text is never cleaned up."), false,
		func(f *settings.Features) *bool { return &f.Rewrite.Cleanup })
}

// ---- The prompt ----

// variableInfo says what a prompt variable holds.
func variableInfo(name string) string {
	switch name {
	case "USER_MAIN_LANGUAGE":
		return i18n.T("The language you mostly speak (Settings → General).")
	case "USER_OTHER_LANGUAGES":
		return i18n.T("The other languages you mix in.")
	case "TARGET_LANGUAGE":
		return i18n.T("The language to translate into (Translate only).")
	case "APP_NAME":
		return i18n.T("The app in front (with App enhancement).")
	}
	return ""
}

// featureTask is the composer's task of a feature.
func featureTask(feature string) compose.Task {
	switch feature {
	case hotkey.Translate:
		return compose.Translate
	case hotkey.Rewrite:
		return compose.Rewrite
	}
	return compose.Transcribe
}

// promptEdit is one layer of a feature's prompt in the editor: its text
// as typed, seen what it was last set from (the saved text, or the
// built-in one), dirty while an edit is not saved yet, and the text
// area's last selection, in runes, where a variable goes (caretSet once
// it was focused).
type promptEdit struct {
	text, seen string
	dirty      bool
	caret      [2]int
	caretSet   bool
}

// prompt is the edit state of the layer key.
func (u *featureUI) prompt(key string) *promptEdit {
	if u.prompts == nil {
		u.prompts = map[string]*promptEdit{}
	}
	e := u.prompts[key]
	if e == nil {
		e = &promptEdit{}
		u.prompts[key] = e
	}
	return e
}

// promptOf is the saved text of a feature's prompt layer ("" = the
// built-in one).
func promptOf(s settings.Settings, feature, key string) string {
	f := featureOf(s, feature)
	if key == compose.LayerTask {
		return f.Prompt
	}
	return f.Prompts[key]
}

// setPrompt puts a prompt layer's text into the settings ("" = the
// built-in one).
func setPrompt(f *settings.Feature, key, text string) {
	if key == compose.LayerTask {
		f.Prompt = text
		return
	}
	m := maps.Clone(f.Prompts)
	if m == nil {
		m = map[string]string{}
	}
	m[key] = text
	if text == "" {
		delete(m, key)
	}
	if len(m) == 0 {
		m = nil
	}
	f.Prompts = m
}

// defaultPrompt is the built-in text of a feature's prompt layer in the
// main language's set, as the editor shows it.
func (a *app) defaultPrompt(feature, key string) string {
	return compose.DefaultPrompt(featureTask(feature), key, compose.TemplateSet(session.MainLanguage(a.prefs, i18n.Locale())))
}

// promptSync sets the editor from the settings where they changed
// elsewhere (or the main language, which picks the built-in texts) and
// nothing typed waits to be saved.
func (a *app) promptSync(feature string) {
	u := a.fui(feature)
	for _, key := range compose.EditableLayers(featureTask(feature)) {
		e := u.prompt(key)
		shown := cmp.Or(promptOf(a.prefs, feature, key), a.defaultPrompt(feature, key))
		if !e.dirty && shown != e.seen {
			e.text, e.seen = shown, shown
		}
	}
}

// takePrompts is the change of the settings that saves every text typed
// and not saved yet, nil for none: a built-in text (in either language)
// or a blank one is saved as "", which follows the main language.
func (a *app) takePrompts() func(*settings.Settings) {
	type change struct{ feature, key, text string }
	var changes []change
	for feature, u := range a.features {
		for key, e := range u.prompts {
			if !e.dirty {
				continue
			}
			e.dirty = false
			v := strings.TrimSpace(e.text)
			if compose.IsDefault(featureTask(feature), key, v) {
				v = ""
			}
			// What promptSync compares with: the saved text as it will
			// show, so the text as typed (and its caret) stays.
			e.seen = cmp.Or(v, a.defaultPrompt(feature, key))
			if v != promptOf(a.prefs, feature, key) {
				changes = append(changes, change{feature, key, v})
			}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return func(s *settings.Settings) {
		for _, c := range changes {
			setPrompt(featureSettings(s, c.feature), c.key, c.text)
		}
	}
}

// savePrompts saves what is typed and not saved yet.
func (a *app) savePrompts() {
	if fn := a.takePrompts(); fn != nil {
		a.updateSettings(fn)
	}
}

// settlePrompts saves what is typed as its field is left: one left blank
// shows the built-in text again.
func (a *app) settlePrompts() {
	a.savePrompts()
	for feature, u := range a.features {
		for key, e := range u.prompts {
			if strings.TrimSpace(e.text) == "" {
				e.text = a.defaultPrompt(feature, key)
				e.seen = e.text
			}
		}
	}
}

// closePrompts ends the editing, on Done and when the page is left.
func (a *app) closePrompts() {
	a.settlePrompts()
	for _, u := range a.features {
		u.editing = false
	}
}

// customPrompt says whether a layer's text as typed is the user's own.
func customPrompt(feature, key, text string) bool {
	return !compose.IsDefault(featureTask(feature), key, text)
}

// typePrompt puts text, typed or inserted, into a layer. The page is
// built again when it became the user's own or the built-in one: the
// layer's reset and what the app adds after it come and go.
func (a *app) typePrompt(feature, key, text string) {
	e := a.fui(feature).prompt(key)
	was := customPrompt(feature, key, e.text)
	e.text, e.dirty = text, true
	if customPrompt(feature, key, text) != was {
		a.bump()
	}
}

// insertVariable puts token at the caret of the layer last focused (the
// Task layer's end when none was), replacing a selection, and saves.
func (a *app) insertVariable(feature, token string) {
	u := a.fui(feature)
	key := cmp.Or(u.layer, compose.LayerTask)
	e := u.prompt(key)
	r := []rune(e.text)
	start, end := len(r), len(r)
	if e.caretSet {
		start, end = min(e.caret[0], len(r)), min(e.caret[1], len(r))
		if start > end {
			start, end = end, start
		}
	}
	a.typePrompt(feature, key, string(r[:start])+token+string(r[end:]))
	at := start + len([]rune(token))
	e.caret, e.caretSet = [2]int{at, at}, true
	a.savePrompts()
}

// promptSaveDelay is how long a prompt waits after the last key before
// it is saved (it is saved at once when the field loses focus).
const promptSaveDelay = 800 * time.Millisecond

// featurePrompt is the feature's prompt: the whole of it to read, or,
// after Edit, its layers, those the user may change as text areas.
func (a *app) featurePrompt(feature string) {
	u := a.fui(feature)
	p := uitext.FeaturePrefix(feature)
	a.promptSync(feature)
	title, tip := i18n.T("Prompt"), promptTip(feature)
	if u.editing {
		sectionTitleAction(p+"-prompt-done", title, tip, icons.Check, i18n.T("Done"), func() {
			a.closePrompts()
			a.bump()
		})
	} else {
		sectionTitleAction(p+"-prompt-edit", title, tip, icons.Pen2, i18n.T("Edit"), func() {
			u.editing, u.layer = true, ""
			a.bump()
		})
	}
	if feature == hotkey.Transcribe && !a.prefs.Features.Transcribe.Enhance {
		caption(i18n.T("Clean-up is off: nothing is sent to a language model."))
	}
	out, err := a.composedPreview(feature)
	switch {
	case err != nil:
		caption(err.Error())
	case u.editing:
		a.promptEditor(feature, out)
	default:
		promptReader(p, out)
	}
}

// promptTip is what the prompt shown leaves out.
func promptTip(feature string) string {
	added := i18n.T("Your dictionary's terms and App enhancement's scene are added when they apply.")
	switch feature {
	case hotkey.Translate:
		return i18n.T("Spoken text, as below; selected text is translated without the clean-up and keeps its form.") + " " + added
	case hotkey.Rewrite:
		return i18n.T("With a selection, as below; with nothing selected the model writes from the instruction and answers with a title and the text.") + " " + added
	}
	return added
}

// promptText is text of the request, to read and to copy from.
func promptText(text string) ui.Element {
	t := curTheme(ui.Current())
	return ui.Text(text).Style(style.FontSize(px(t, fsCaption)), style.Font("monospace")).Selectable()
}

// promptReader is the prompt to read, in a box of its own that scrolls:
// it is longer than the rest of the page.
func promptReader(p string, out compose.Output) {
	t := curTheme(ui.Current())
	k := tok(t)
	ui.ScrollView().Key(p+"-prompt-text").Label(i18n.T("Prompt")).Style(
		style.MaxHeight(px(t, 320)), style.NoShrink(true),
		style.Padding(px(t, sp3)), style.Gap(px(t, sp2)),
		style.Radius(px(t, radiusCard)), style.Background(k.Subtle),
	).Children(func() {
		sectionTitleText(i18n.T("System prompt"))
		promptText(out.System)
		sectionTitle(i18n.T("User message (an example)"))
		promptText(out.User)
	})
}

// layerTitle names a layer of the prompt.
func layerTitle(feature string, l compose.LayerText) string {
	switch l.Key {
	case compose.LayerRole:
		return i18n.T("Role")
	case compose.LayerCleanup:
		if feature == hotkey.Rewrite {
			return i18n.T("Clean up the instruction")
		}
		return i18n.T("Basic clean-up")
	case compose.LayerStructure:
		return i18n.T("Structure")
	case compose.LayerForm:
		return i18n.T("Format")
	case compose.LayerTask:
		return i18n.T("Task")
	}
	switch l.Layer {
	case "input", "selection":
		return i18n.T("Input")
	case "output":
		return i18n.T("Output")
	}
	return "" // what the app adds after an edited layer
}

// promptEditor is the prompt by layer, in order: a text area for each
// one the user may change, the app's as plain text between them.
func (a *app) promptEditor(feature string, out compose.Output) {
	t := curTheme(ui.Current())
	k := tok(t)
	u := a.fui(feature)
	if !slices.ContainsFunc(out.Parts, func(l compose.LayerText) bool { return l.Key != "" && l.Key == u.layer }) {
		u.layer = "" // its switch went off
	}
	a.variableChips(feature)
	last := ""
	for _, l := range out.Parts {
		title := layerTitle(feature, l)
		if l.Key != "" {
			last = l.Key
			a.layerEditor(feature, l.Key, title)
			continue
		}
		ui.Column().Key("layer-"+l.Layer+"-"+last).Style(style.Gap(px(t, sp1)), style.NoShrink(true)).Children(func() {
			if title != "" {
				sectionTitleText(title)
			}
			promptText(l.Text).Style(style.TextColor(k.Text2))
		})
	}
}

// layerEditor is one layer to edit, with its way back to the built-in
// text while it is the user's own.
func (a *app) layerEditor(feature, key, title string) {
	c := ui.Current()
	t := curTheme(c)
	u := a.fui(feature)
	e := u.prompt(key)
	ui.Column().Key("layer-"+key).Style(style.Gap(px(t, sp1)), style.NoShrink(true)).Children(func() {
		ui.Row().Style(style.Align(style.Center)).Children(func() {
			sectionTitleText(title)
			ui.Spacer()
			if customPrompt(feature, key, e.text) {
				rowEndButton(icons.Refresh, i18n.T("Reset to default")).Key("reset").Label(i18n.T("Reset %s to default", title)).OnClick(func() {
					a.typePrompt(feature, key, "")
					a.settlePrompts()
					a.bump()
				})
			}
		})
		sig := bindSig(a, &e.text)
		in := uiTextArea(sig).Lines(2, 20)
		mark := func() {
			start, end := in.TextSelection()
			e.caret, e.caretSet = [2]int{start, end}, true
		}
		in.Key("text").Label(i18n.T("Prompt for %s", title)).Style(style.MinHeight(0), style.FontSize(px(t, fsCaption)), style.Font("monospace")).OnFocus(func(focused bool) {
			mark()
			if focused {
				u.layer = key
				return
			}
			c.Post(func() {
				a.settlePrompts()
				a.bump()
			})
		})
		in.OnChange(func() {
			a.typePrompt(feature, key, sig.Get())
			mark()
			u.promptSeq++
			if seq := u.promptSeq; a.win != nil {
				time.AfterFunc(promptSaveDelay, func() {
					a.post(func() {
						if u.promptSeq == seq {
							a.savePrompts()
						}
					})
				})
			}
		})
	})
}

// variableChips are the variables a prompt may use, inserted at the
// caret; what each holds is its tooltip.
func (a *app) variableChips(feature string) {
	t := curTheme(ui.Current())
	k := tok(t)
	ui.Row().Key(uitext.FeaturePrefix(feature)+"-vars").Style(style.Wrap(true), style.Gap(px(t, 6)), style.NoShrink(true)).Children(func() {
		for _, name := range compose.TaskVariables(featureTask(feature)) {
			token := "{{" + name + "}}"
			b := ui.ButtonBase().Key("var-"+name).Style(
				style.Padding(px(t, 2), px(t, 6)),
				style.Radius(px(t, radiusChip)),
				style.Background(k.Hover),
				style.Hover(style.Background(k.Pressed)),
				style.NoShrink(true),
			).Label(i18n.T("Insert %s", token)).Tooltip(variableInfo(name))
			b.Children(func() {
				ui.Text(token).Style(style.FontSize(px(t, fsCaption)), style.Font("monospace"), style.SingleLine(true))
			})
			b.OnClick(func() {
				a.insertVariable(feature, token)
				a.bump()
			})
		}
	})
}

// rewriteSample is the instruction and the selection Rewrite's preview
// shows.
func rewriteSample() (instruction, selection string) {
	return i18n.T("um make it shorter, no, more formal"), i18n.T("hey, the release slips to thursday because the tests are still running, sorry!")
}

// composedPreview is the request a session would send with the settings
// and the prompts as typed, for the sample text.
func (a *app) composedPreview(feature string) (compose.Output, error) {
	g := a.prefs.General
	var f settings.Feature
	for key, e := range a.fui(feature).prompts {
		if customPrompt(feature, key, e.text) {
			setPrompt(&f, key, e.text)
		}
	}
	in := compose.Input{
		TaskPrompt: f.Prompt, Prompts: f.Prompts, MainLanguage: session.MainLanguage(a.prefs, i18n.Locale()), OtherLanguages: g.OtherLanguages,
	}
	switch feature {
	case hotkey.Translate:
		f := a.prefs.Features.Translate
		in.Task, in.Cleanup, in.Text = compose.Translate, f.Cleanup, trySample()
		in.TargetLanguage = session.TranslateTarget(a.prefs, i18n.Locale(), "")
	case hotkey.Rewrite:
		in.Task, in.Cleanup = compose.Rewrite, a.prefs.Features.Rewrite.Cleanup
		in.Instruction, in.Text = rewriteSample()
	default:
		f := a.prefs.Features.Transcribe
		in.Task, in.Cleanup, in.Structure, in.Text = compose.Transcribe, f.Cleanup, f.Structure, trySample()
	}
	return compose.Build(in)
}
