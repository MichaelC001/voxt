package main

// A feature page's shortcuts, its first card (feature_page.go): its rows of
// shortcuts with their triggers, choosing or typing a chord, and Transcribe's
// paste-the-last-result row. Keys another ActNow app uses too say so
// under the row, as they are chosen or typed; saving stays allowed.

import (
	"fmt"
	"slices"

	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// keyRow is a shortcut's controls.
type keyRow struct {
	sel    string // the select's label
	custom bool   // "Custom" chosen: the keys are typed
	text   string // the typed keys
	trig   int    // 0 tap, 1 double tap, 2 long press
	edited bool   // the typed keys are not saved yet
}

// keyPresets are the shortcuts the selects offer, in the grammar of
// internal/hotkey: the defaults first (the ActNow family's, right
// Option), then fn's (Auralink's defaults, for those without it), a key
// combo that works without Accessibility, and two mouse buttons (the
// forward one is typed: MouseForward). No more than ten: a longer list
// scrolls in the popup. Right Control is left out: Mac laptops'
// keyboards have none; so are right ⇧ and ⌃⌥ Space (macOS's input
// source switch), which are typed.
var keyPresets = []string{
	"RightOption", "RightOption+Shift", "Control+RightOption",
	"RightCommand",
	"Fn", "Fn+Shift", "Fn+Control",
	"Option+Space",
	hotkey.MouseMiddle, hotkey.MouseBack,
}

// triggers are the settings' triggers in the segmented control's order.
var triggers = []string{settings.TriggerTap, settings.TriggerDouble, settings.TriggerLong}

func triggerIndex(t string) int {
	if i := slices.Index(triggers, t); i >= 0 {
		return i
	}
	return 0
}

// ---- Shortcuts ----

// featureSync sets a feature's shortcut controls from the settings when
// they changed elsewhere (or the language did: the labels are
// translated).
func (a *app) featureSync(feature string) {
	u := a.fui(feature)
	seen := a.featureKeysKey(feature)
	if seen == u.seen {
		return
	}
	u.seen = seen
	hs := hotkey.HotkeysOf(a.prefs.Features, feature)
	u.rows = make([]keyRow, len(hs))
	for i, h := range hs {
		u.rows[i] = keyRow{sel: uitext.HotkeyText(h.Keys), text: h.Keys, trig: triggerIndex(h.Trigger)}
	}
	pl := a.prefs.Features.PasteLast.Keys
	u.paste = keyRow{sel: uitext.HotkeyText(pl), text: pl}
	if pl == "" {
		u.paste.sel = i18n.T("Off")
	}
}

func (a *app) featureKeysKey(feature string) string {
	f := a.prefs.Features
	return fmt.Sprint(hotkey.HotkeysOf(f, feature), f.PasteLast, i18n.Locale())
}

// keyOptions are a select's options for a binding whose keys are cur:
// the presets, cur when it is none of them, then "Custom" (and "Off"
// first with off). byLabel maps each label to its keys.
func keyOptions(cur string, off bool) (opts []string, byLabel map[string]string) {
	opts = make([]string, 0, len(keyPresets)+3)
	byLabel = make(map[string]string, len(keyPresets)+2)
	if off {
		opts = append(opts, i18n.T("Off"))
		byLabel[i18n.T("Off")] = ""
	}
	for _, p := range keyPresets {
		l := uitext.HotkeyText(p)
		opts = append(opts, l)
		byLabel[l] = p
	}
	// HotkeyText already canonicalizes aliases and modifier order.
	if cur != "" && !slices.Contains(keyPresets, cur) {
		l := uitext.HotkeyText(cur)
		if _, dup := byLabel[l]; !dup {
			opts = append(opts, l)
			byLabel[l] = cur
		}
	}
	opts = append(opts, i18n.T("Custom"))
	return opts, byLabel
}

// setHotkeys changes a feature's shortcuts with fn, on the settings' own
// copy.
func (a *app) setHotkeys(feature string, resync bool, fn func(hs []settings.Hotkey) []settings.Hotkey) {
	a.updateSettings(func(s *settings.Settings) {
		f := featureSettings(s, feature)
		f.Hotkeys = fn(slices.Clone(f.Hotkeys))
	})
	u := a.fui(feature)
	if resync {
		u.seen = ""
	} else {
		u.seen = a.featureKeysKey(feature) // the controls already show it
	}
}

// newHotkey is the shortcut "Add a shortcut" adds: the first preset no
// feature uses.
func newHotkey(f settings.Features) settings.Hotkey {
	var used []hotkey.Chord
	for _, feat := range hotkey.AllFeatures {
		for _, h := range hotkey.HotkeysOf(f, feat) {
			if c, err := hotkey.Parse(h.Keys); err == nil {
				used = append(used, c)
			}
		}
	}
	for _, p := range keyPresets {
		pc, _ := hotkey.Parse(p)
		if !slices.ContainsFunc(used, pc.Overlaps) {
			return settings.Hotkey{Keys: p, Trigger: settings.TriggerTap}
		}
	}
	return settings.Hotkey{Keys: keyPresets[0], Trigger: settings.TriggerDouble}
}

// recordedKeys are the keys a shortcut's controls show: the typed ones
// while they parse, else saved.
func recordedKeys(r keyRow, saved string) string {
	if r.custom && r.edited {
		if ch, err := hotkey.Parse(r.text); err == nil {
			return ch.String()
		}
	}
	return saved
}

// chooseKeys applies a choice of a feature's i-th shortcut select.
func (a *app) chooseKeys(feature string, i int, r *keyRow, byLabel map[string]string) {
	if r.sel == i18n.T("Custom") {
		r.custom, r.text = true, ""
		if hs := hotkey.HotkeysOf(a.prefs.Features, feature); i < len(hs) {
			r.text = hs[i].Keys
		}
		a.bump()
		return
	}
	keys, ok := byLabel[r.sel]
	if !ok {
		return
	}
	r.custom, r.text = false, keys
	a.saveKeys(feature, i, keys)
}

func (a *app) saveKeys(feature string, i int, keys string) {
	if feature == hotkey.PasteLast {
		a.setPasteLast(keys)
		return
	}
	a.setHotkeys(feature, false, func(hs []settings.Hotkey) []settings.Hotkey {
		if i < len(hs) {
			hs[i].Keys = keys
		}
		return hs
	})
}

func (a *app) setPasteLast(keys string) {
	a.updateSettings(func(s *settings.Settings) {
		s.Features.PasteLast = settings.Hotkey{Keys: keys, Trigger: settings.TriggerTap}
	})
	u := a.fui(hotkey.Transcribe)
	u.seen = a.featureKeysKey(hotkey.Transcribe)
}
