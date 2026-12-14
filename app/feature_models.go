package main

// A feature page's Models section and Transcribe's clean-up layers
// (feature_page.go).

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// ---- Models ----

func (a *app) featureModels(feature string) {
	c := ui.Current()
	t := curTheme(c)
	p := uitext.FeaturePrefix(feature)
	u := a.fui(feature)
	f := featureOf(a.prefs, feature)
	enhance := feature != hotkey.Transcribe || a.prefs.Features.Transcribe.Enhance
	// The installed local models, then the ready remote services
	// (internal/remote): a remote one only when the user picks it; not
	// those hidden on the Models page, but the current choice
	// (models_hide.go).
	allA, allL := a.installed(local.ASR), local.ForFeature(a.installed(local.LLM), feature)
	sectionTitleTip(i18n.T("Models"), i18n.T("Automatic: the best installed local model. A remote service is used only if you choose it."))
	opened := false // one "Open Models" per page
	openModels := func() {
		if opened {
			return
		}
		opened = true
		ui.Button(i18n.T("Open Models")).Key(p + "-open-models").OnClick(func() {
			a.navigate(modelsPath)
		})
	}
	mA, okA := local.Choose(allA, f.ASR)
	mL, okL := local.Choose(allL, f.LLM)
	if !okA {
		if feature == hotkey.Translate {
			notice(p+"-no-asr", noticeInfo, i18n.T("No speech model: only selected text can be translated."), "", openModels, nil)
		} else {
			notice(p+"-no-asr", noticeWarn, i18n.T("No speech model installed."), "", openModels, nil)
		}
	}
	if !okL && feature != hotkey.Transcribe {
		notice(p+"-no-llm", noticeWarn, i18n.T("No language model installed."), "", openModels, nil)
	}
	var asrLabel, llmLabel string
	switch feature {
	case hotkey.Translate:
		asrLabel, llmLabel = i18n.T("Speech model for Translate"), i18n.T("Language model for Translate")
	case hotkey.Rewrite:
		asrLabel, llmLabel = i18n.T("Speech model for Rewrite"), i18n.T("Language model for Rewrite")
	default:
		asrLabel, llmLabel = i18n.T("Speech model for Transcribe"), i18n.T("Language model for Transcribe")
	}
	modelSelect := func(kind local.Kind, title, label, want string, all []local.Model, selected *string, enabled bool) {
		key := p + "-" + string(kind)
		ready := a.shownModels(all, want)
		opts, auto := modelOptions(ready, all)
		*selected = auto
		for i, m := range ready {
			if m.ID == want {
				*selected = opts[i+1]
				break
			}
		}
		settingRow(key, title, "", func() {
			sig := bindSig(a, selected)
			ui.Select(sig, opts).Key(key+"-sel").Label(label).
				Style(style.Width(px(t, 260)), style.Shrink(1), style.MinWidth(px(t, 160))).
				Disabled(len(all) == 0 || !enabled).OnChange(func() {
				*selected = sig.Get()
				id := modelID(opts, ready, *selected)
				a.updateSettings(func(s *settings.Settings) { setFeatureModel(s, kind, feature, id) })
			})
		})
	}
	modelSelect(local.ASR, i18n.T("Speech recognition"), asrLabel, f.ASR, allA, &u.asr, true)
	if okA && mA.Remote {
		notice(p+"-remote-asr", noticeInfo, i18n.T("Your recordings are sent to %s to be recognised.", modelChoice(mA)), "", nil, nil)
	}
	modelSelect(local.LLM, i18n.T("Language model"), llmLabel, f.LLM, allL, &u.llm, enhance)
	if okL && mL.Remote && enhance {
		notice(p+"-remote-llm", noticeInfo, i18n.T("Recognised and selected text is sent to %s.", modelChoice(mL)), "", nil, nil)
	}
	if feature == hotkey.Transcribe && !okL && enhance {
		notice("tr-no-llm", noticeInfo, i18n.T("No language model: the text is typed as recognised."), "", openModels, nil)
	}
}

// modelChoice is how a select names a model: a local model's name, a
// remote service's name and model.
func modelChoice(m local.Model) string {
	if m.Remote {
		return i18n.T("%s · %s (remote)", m.Name, m.Detail)
	}
	return m.Name
}

// modelOptions are a model select's labels: "Automatic: X" (the
// recommended local model of all, hidden or not: hiding changes no
// choice), then the models of ready (the installed models and the ready
// remote services the select offers).
func modelOptions(ready, all []local.Model) (opts []string, auto string) {
	auto = i18n.T("Automatic")
	if m, ok := local.Choose(all, ""); ok {
		auto = i18n.T("Automatic: %s", m.Name)
	}
	opts = make([]string, len(ready)+1)
	opts[0] = auto
	for i, m := range ready {
		opts[i+1] = modelChoice(m)
	}
	return opts, auto
}

// modelID is the id a select's label stands for, "" for automatic.
func modelID(opts []string, ready []local.Model, label string) string {
	if j := slices.Index(opts, label); j > 0 {
		return ready[j-1].ID
	}
	return ""
}

// ---- Clean-up ----

func (a *app) trEnhance() {
	sectionTitle(i18n.T("Clean-up"))
	off := !a.prefs.Features.Transcribe.Enhance
	a.featureSwitch("tr-enhance", i18n.T("Clean up with a language model"),
		i18n.T("If the model fails or is slow, the recognised text is typed."), false,
		func(f *settings.Features) *bool { return &f.Transcribe.Enhance })
	a.featureSwitch("tr-cleanup", i18n.T("Basic clean-up"),
		i18n.T("Removes fillers, fixes punctuation, turns spoken \"comma\" or \"new line\" into marks."), off,
		func(f *settings.Features) *bool { return &f.Transcribe.Cleanup })
	a.featureSwitch("tr-structure", i18n.T("Structure"),
		i18n.T("Lists for steps or items, paragraphs for a long text."), off,
		func(f *settings.Features) *bool { return &f.Transcribe.Structure })
}
