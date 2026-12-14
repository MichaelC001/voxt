package main

// A local model's Settings dialog (Voxt's per-model configuration
// sheets: CustomLLMGenerationSettingsSheet, MLXASRConfigurationSheet),
// opened from its card's menu: the knobs its family takes
// (models_settings.go), switches first, then the numbers, each empty for
// Automatic with VoxtMini's value in its ⓘ. Changes are saved as typed;
// Reset to defaults clears them all.

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/knobs"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// modelSettingsForm is the open dialog: its model, the numbers as typed
// (by knob), the saved values they were last set from (seen) and the
// label of the field that does not read as a number in range.
type modelSettingsForm struct {
	id   string
	vals map[knobs.Knob]string
	seen settings.ModelParams
	bad  *ui.Signal[string]
}

// openModelSettings opens model id's Settings dialog.
func (a *app) openModelSettings(id string) {
	a.modelSet = &modelSettingsForm{id: id}
	a.bump()
}

// setParam sets numeric knob k of p to v (nil: Automatic).
func setParam(p *settings.ModelParams, k knobs.Knob, v *float64) {
	n := 0
	if v != nil {
		n = int(*v)
	}
	switch k {
	case knobs.Temperature:
		p.Temperature = v
	case knobs.TopP:
		p.TopP = v
	case knobs.MinP:
		p.MinP = v
	case knobs.RepetitionPenalty:
		p.RepetitionPenalty = v
	case knobs.TopK:
		p.TopK = n
	case knobs.MaxTokens:
		p.MaxTokens = n
	}
}

// sync keeps partial edits until the saved numbers change elsewhere.
func (f *modelSettingsForm) sync(p settings.ModelParams) {
	f.seen.Think, f.seen.DetectLanguage = p.Think, p.DetectLanguage
	if f.vals != nil && reflect.DeepEqual(f.seen, p) {
		return
	}
	f.seen, f.bad = p, ui.NewSignal("")
	f.vals = map[knobs.Knob]string{
		knobs.Temperature:       floatText(p.Temperature),
		knobs.TopP:              floatText(p.TopP),
		knobs.MinP:              floatText(p.MinP),
		knobs.RepetitionPenalty: floatText(p.RepetitionPenalty),
		knobs.TopK:              intText(p.TopK),
		knobs.MaxTokens:         intText(p.MaxTokens),
	}
}

// Both model dialogs take an empty field for Automatic and reject
// non-finite values (ParseFloat accepts NaN).
func modelNumber(s string, lo, hi float64) (*float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	v, err := strconv.ParseFloat(s, 64)
	return &v, err == nil && v >= lo && v <= hi
}

// parse reads the numbers over saved (whose switches stay): the
// settings, or the label of the first field out of its range.
func (f *modelSettingsForm) parse(saved settings.ModelParams, fields []knobs.Field) (settings.ModelParams, string) {
	p := saved
	for _, fl := range fields {
		if fl.Knob.Switch() {
			continue
		}
		v, ok := modelNumber(f.vals[fl.Knob], fl.Min, fl.Max)
		if !ok || v != nil && fl.Knob.Whole() && *v != float64(int(*v)) {
			return p, knobLabel(fl.Knob)
		}
		setParam(&p, fl.Knob, v)
	}
	return p, ""
}

// knobLabel is a knob's name.
func knobLabel(k knobs.Knob) string {
	switch k {
	case knobs.Thinking:
		return i18n.T("Thinking")
	case knobs.MainLanguage:
		return i18n.T("Use the main language")
	case knobs.Temperature:
		return i18n.T("Temperature")
	case knobs.TopP:
		return i18n.T("Top-p")
	case knobs.TopK:
		return i18n.T("Top-k")
	case knobs.MinP:
		return i18n.T("Min-p")
	case knobs.RepetitionPenalty:
		return i18n.T("Repetition penalty")
	case knobs.MaxTokens:
		return i18n.T("Max output tokens")
	}
	return string(k)
}

// autoText is a field's Automatic value(s): one, or per task.
func autoText(f knobs.Field) string {
	v := func(x float64) string {
		if x == 0 && (f.Knob == knobs.TopK || f.Knob == knobs.MinP) {
			return i18n.T("off")
		}
		return floatText(&x)
	}
	a := f.Auto
	switch {
	case len(a) == 0:
		return ""
	case len(a) < 3 || a[0] == a[1] && a[1] == a[2]:
		return v(a[0])
	case a[0] == a[1]:
		return i18n.T("%s for clean-up and translation, %s for Rewrite", v(a[0]), v(a[2]))
	}
	return i18n.T("%s for clean-up, %s for translation, %s for Rewrite", v(a[0]), v(a[1]), v(a[2]))
}

// knobInfo is a field's ⓘ: what it does, its range, its Automatic.
func knobInfo(f knobs.Field) string {
	rng := floatText(&f.Min) + "–" + floatText(&f.Max)
	switch f.Knob {
	case knobs.Thinking:
		return i18n.T("Slower answers. Off by default.")
	case knobs.MainLanguage:
		return i18n.T("Off: the model detects the language.")
	case knobs.Temperature:
		return i18n.T("%s: higher writes more freely. Automatic: %s.", rng, autoText(f))
	case knobs.TopP:
		return i18n.T("%s: lower keeps to the likeliest words. Automatic: %s.", rng, autoText(f))
	case knobs.TopK:
		return i18n.T("%s: chooses among this many likeliest words. Automatic: %s.", rng, autoText(f))
	case knobs.MinP:
		return i18n.T("%s: drops words far less likely than the likeliest. Automatic: %s.", rng, autoText(f))
	case knobs.RepetitionPenalty:
		return i18n.T("%s: above 1 repeats less. Automatic: %s.", rng, autoText(f))
	case knobs.MaxTokens:
		return i18n.T("%s. Automatic: by the input's length, at most %s.", rng, autoText(f))
	}
	return ""
}

// switchOn is a switch knob's state in p.
func switchOn(p settings.ModelParams, k knobs.Knob) bool {
	if k == knobs.Thinking {
		return p.Think
	}
	return !p.DetectLanguage
}

// modelSettingsDialog is the open dialog.
func (a *app) modelSettingsDialog() {
	c := ui.Current()
	f := a.modelSet
	if f == nil {
		return
	}
	t := curTheme(c)
	id := f.id
	fields := modelKnobs(id)
	saved := a.prefs.Models.ParamsOf(id)
	f.sync(saved)
	save := func(p settings.ModelParams) {
		// Keep the spelling as typed ("0." stays while 0 is saved).
		f.seen = p.Normalized()
		a.updateSettings(func(s *settings.Settings) { s.Models.Params = s.Models.WithParams(id, p) })
	}
	open := draftDialogOpen(func() { a.modelSet = nil })
	a.dialogFrame("model-set", open, uitext.ModelName(id), "", 520, func() {
		for _, fl := range fields {
			if !fl.Knob.Switch() {
				continue
			}
			knob := fl.Knob
			onSig := ui.NewSignal(switchOn(saved, knob))
			formRow("model-set-"+string(knob), knobLabel(knob), knobInfo(fl), func() {
				ui.Switch(onSig, "").Key("model-set-sw-" + string(knob)).Label(knobLabel(knob)).OnChange(func() {
					on := onSig.Get()
					p := a.prefs.Models.ParamsOf(id)
					if knob == knobs.Thinking {
						p.Think = on
					} else {
						p.DetectLanguage = !on
					}
					save(p)
				})
			})
		}
		ui.Row().Style(style.Gap(px(t, sp3)), style.Wrap(true)).Children(func() {
			for _, fl := range fields {
				if fl.Knob.Switch() {
					continue
				}
				knob := fl.Knob
				vSig := ui.NewSignal(f.vals[knob])
				ui.Column().Style(style.Grow(1), style.Basis(px(t, 200))).Children(func() { // two by two
					fieldInfo(knobLabel(knob), knobInfo(fl), func() {
						ui.TextInput(vSig).Placeholder(i18n.T("Automatic")).OnChange(func() {
							f.vals[knob] = vSig.Get()
							p, bad := f.parse(a.prefs.Models.ParamsOf(id), fields)
							f.bad.Set(bad)
							if bad == "" {
								save(p)
							}
						}).Key("model-set-" + string(knob)).Label(knobLabel(knob))
					})
				})
			}
		})
		ui.Dynamic(func() {
			if b := f.bad.Get(); b != "" {
				caption(i18n.T("%s is out of range.", b)).Key("model-set-bad").Style(style.TextColor(tok(t).Danger))
			}
		})
	}, func() {
		typed := false
		for _, fl := range fields {
			typed = typed || f.vals[fl.Knob] != ""
		}
		ghostButton(i18n.T("Reset to default")).Key("model-set-reset").Disabled(func() bool {
			return saved.IsZero() && !typed && f.bad.Get() == ""
		}).OnClick(func() {
			clear(f.vals)
			f.bad.Set("")
			save(settings.ModelParams{})
		})
		ui.Spacer()
		primaryButton(i18n.T("Done")).Key("model-set-done").OnClick(func() { open.Set(false) })
	})
}
