package main

// The feature pages: Transcribe (/transcribe), Translate
// (/translate) and Rewrite (/rewrite) share one structure: the feature's
// shortcuts (and, on Transcribe, the shared "paste the last result"),
// Translate's and Rewrite's own settings (Translate's target language,
// clean-up and card; Rewrite's instruction clean-up), the models it uses,
// Transcribe's clean-up layers, the user's rules with a preview of the
// whole prompt, and a Try area that runs a session whose result stays on
// the page. "Add a shortcut" is in the header.
//
// Every change goes through a.updateSettings, which also sends the
// shortcuts to the helper again. A page keeps only what its controls
// edit (the selects' labels, a custom shortcut being typed, the rules
// before they are saved), set again from the settings when they change
// elsewhere; each feature has its own (featureUI).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// transcribeState is the feature pages' view state, one featureUI per
// feature (hotkey.Transcribe, Translate, Rewrite).
type transcribeState struct {
	features map[string]*featureUI
}

// featureUI is a feature page's view state.
type featureUI struct {
	// rows are the shortcuts' controls, paste paste-last's (Transcribe);
	// seen is what they were last set from.
	rows  []keyRow
	paste keyRow
	seen  string
	// asr and llm are the models' selects.
	asr, llm string
	// lang is Translate's target select.
	lang string
	// prompt is the task prompt as typed; promptSeen what it was last
	// set from (the saved prompt, or the built-in one); promptDirty an
	// edit not saved yet, promptSeq which edit (its timer saves only the
	// last one); caret the editor's last selection, in runes, where a
	// variable goes (caretSet once it was focused).
	prompt      string
	promptSeen  string
	promptDirty bool
	promptSeq   int
	caret       [2]int
	caretSet    bool
	preview     bool
	// block says why the Try area's Start did not start.
	block *sessionNotice
}

// fui is feature's page state.
func (a *app) fui(feature string) *featureUI {
	if a.features == nil {
		a.features = map[string]*featureUI{}
	}
	u := a.features[feature]
	if u == nil {
		u = &featureUI{}
		a.features[feature] = u
	}
	return u
}

// featureKind is a feature's session kind.
func featureKind(feature string) store.Kind {
	switch feature {
	case hotkey.Translate:
		return store.KindTranslate
	case hotkey.Rewrite:
		return store.KindRewrite
	}
	return store.KindTranscribe
}

// ---- The page ----

// transcribePage builds the Transcribe page.
func (a *app) transcribePage() { a.featurePage(hotkey.Transcribe) }

// translatePage builds the Translate page.
func (a *app) translatePage() { a.featurePage(hotkey.Translate) }

// rewritePage builds the Rewrite page.
func (a *app) rewritePage() { a.featurePage(hotkey.Rewrite) }

// featureTip is the ⓘ beside a feature page's title: how it works, and
// what its shortcuts do besides (the page has no Shortcuts title of its
// own: its first card is the shortcuts, whose triggers tell their own
// tooltips).
func (a *app) featureTip(feature string) string {
	switch feature {
	case hotkey.Translate:
		return i18n.T("Select text to translate it in place; with nothing selected, speak.")
	case hotkey.Rewrite:
		return i18n.T("Select text and say how to change it, or say what to write.") +
			" " + i18n.T("While the answer card shows, the shortcut asks a follow-up.")
	}
	return "" // Transcribe: press and speak, nothing to explain
}

// featurePage builds a feature's page.
func (a *app) featurePage(feature string) {
	c := ui.Current()
	t := curTheme(c)
	p := uitext.FeaturePrefix(feature)
	pageHeaderTip(uitext.FeatureTitle(feature), a.featureTip(feature), func() { a.featureAddKey(feature) })
	ui.ScrollView().Key(p+"-scroll").TrackScroll(a.scrollOf("page/"+p)).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Padding(0, px(t, sp6), px(t, sp6)), s.Gap(px(t, sp3)), s.MaxWidth(px(t, 880))).Children(func() {
			// No titles over the shortcuts and the feature's own settings,
			// which would only repeat the page's (翻译, 转写): they are its
			// first card and the rows under it, before the Models section.
			a.featureShortcuts(feature)
			switch feature {
			case hotkey.Translate:
				a.translateSettings()
			case hotkey.Rewrite:
				a.rewriteSettings()
			}
			a.featureModels(feature)
			if feature == hotkey.Transcribe {
				a.trEnhance() // its Clean-up section: the language model's work
			}
			a.featurePrompt(feature)
			a.featureTry(feature)
		})
	})
}

// featureSwitch binds the same field in the page and the settings update.
func (a *app) featureSwitch(key, title, tip string, disabled bool, field func(*settings.Features) *bool) {
	settingRow(key, title, tip, func() {
		sig := bindSig(a, field(&a.prefs.Features))
		ui.Switch(sig, "").Key(key + "-switch").Label(title).Disabled(disabled).OnChange(func() {
			on := sig.Get()
			a.updateSettings(func(s *settings.Settings) { *field(&s.Features) = on })
		})
	})
}
