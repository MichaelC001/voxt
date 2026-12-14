package main

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// featureAddKey is "Add a shortcut", in the feature page's header: the
// shortcuts are the page's first card, without a title of their own.
func (a *app) featureAddKey(feature string) {
	quietButton(icons.Add, i18n.T("Add a shortcut")).Key(uitext.FeaturePrefix(feature) + "-add-key").OnClick(func() {
		h := newHotkey(a.prefs.Features)
		a.setHotkeys(feature, true, func(hs []settings.Hotkey) []settings.Hotkey { return append(hs, h) })
	})
}

func (a *app) featureShortcuts(feature string) {
	c := ui.Current()
	t := curTheme(c)
	p := uitext.FeaturePrefix(feature)
	u := a.fui(feature)
	a.featureSync(feature)
	a.shortcutNotice(p)
	problems := uitext.HotkeyProblems(a.prefs.Features)
	card().Key(p + "-keys-card").Style(style.Gap(px(t, sp2))).Children(func() {
		hs := hotkey.HotkeysOf(a.prefs.Features, feature)
		if len(hs) == 0 {
			if feature == hotkey.Transcribe && a.prefs.General.MenuBar {
				caption(i18n.T("No shortcut: start from the menu bar, or add one."))
			} else {
				caption(i18n.T("No shortcut: add one to use this feature."))
			}
		}
		for i := range hs {
			if i >= len(u.rows) {
				break
			}
			if i > 0 {
				ui.Box().Style(style.Height(1), style.Background(tok(t).Line), style.NoShrink(true))
			}
			a.keyRowView(feature, i, hs[i], problems[feature][i])
		}
	})
	if feature == hotkey.Transcribe {
		a.trPasteRow(problems[hotkey.PasteLast][0])
	}
}

// keyRowView is the i-th shortcut: its keys, its trigger, a mark when it
// needs Accessibility, Remove; the typed keys when custom; its problems.
func (a *app) keyRowView(feature string, i int, h settings.Hotkey, problems []string) {
	c := ui.Current()
	t := curTheme(c)
	r := &a.fui(feature).rows[i]
	n := i + 1
	ui.Column().Key(fmt.Sprintf("%s-key-%d", uitext.FeaturePrefix(feature), i)).Style(style.Gap(px(t, 6))).Children(func() {
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(px(t, sp2)), style.Align(style.Center), style.Grow(1), style.MinWidth(0)).Children(func() {
				a.keySelect(feature, i, r, h.Keys, "sel", i18n.T("Keys of shortcut %d", n)).Style(style.Shrink(1), style.MinWidth(px(t, 120)))
				tips := []string{
					i18n.T("Press to start, press again to stop."),
					i18n.T("Press twice quickly to start; once more to stop."),
					i18n.T("Record while you hold the keys; release to stop."),
				}
				trigSig := ui.NewSignal(r.trig)
				segmentedSome(trigSig, []string{i18n.T("Tap"), i18n.T("Double tap"), i18n.T("Long press")}, nil, tips).
					Key("trig").
					Label(i18n.T("Trigger of shortcut %d", n)).
					OnChange(func() {
						idx := trigSig.Get()
						r.trig = idx
						trig := triggers[idx]
						a.setHotkeys(feature, false, func(hs []settings.Hotkey) []settings.Hotkey {
							if i < len(hs) {
								hs[i].Trigger = trig
							}
							return hs
						})
					})
			})
			a.shortcutMark(h)
			iconButton(icons.TrashBinMinimalistic, i18n.T("Remove shortcut %d", n)).Key("rm").OnClick(func() {
				a.setHotkeys(feature, true, func(hs []settings.Hotkey) []settings.Hotkey {
					if i < len(hs) {
						hs = slices.Delete(hs, i, i+1)
					}
					return hs
				})
			})
		})
		if r.custom {
			a.customKeys(r, i18n.T("Custom keys of shortcut %d", n), func(keys string) {
				a.saveKeys(feature, i, keys)
			})
		}
		problemLines(problems)
		textSig := bindSig(a, &r.text)
		ui.Dynamic(func() {
			_ = textSig.Get()
			a.usedByView(recordedKeys(*r, h.Keys)) // settings_shortcuts_family.go: another app's keys
		})
	})
}

// keySelect serves both feature shortcuts and Paste last (which also offers Off).
func (a *app) keySelect(feature string, i int, r *keyRow, cur, key, label string) ui.Element {
	opts, byLabel := keyOptions(cur, feature == hotkey.PasteLast)
	if r.custom {
		r.sel = i18n.T("Custom")
	} else if !slices.Contains(opts, r.sel) {
		r.sel = uitext.HotkeyText(cur)
	}
	sig := ui.NewSignal(r.sel)
	return ui.Select(sig, opts).Key(key).Label(label).Style(style.Width(px(curTheme(ui.Current()), 180))).OnChange(func() {
		r.sel = sig.Peek()
		a.chooseKeys(feature, i, r, byLabel)
	})
}

// customKeys is the field for typed keys: they are saved (in canonical
// spelling) on Return or when the field loses the focus, if they parse;
// until then it says why not. Not on every key: on the way to
// "Control+Option+K" the field says "Control", a shortcut of its own.
func (a *app) customKeys(r *keyRow, label string, save func(keys string)) {
	c := ui.Current()
	t := curTheme(c)
	textSig := bindSig(a, &r.text)
	commit := func() {
		ch, err := hotkey.Parse(r.text)
		if r.edited && err == nil {
			r.edited = false
			r.text = ch.String()
			textSig.Set(r.text)
			save(r.text)
		}
	}
	in := ui.TextInput(textSig).Placeholder("Control+Option+Space").OnChange(func() {
		r.text = textSig.Get()
		r.edited = true
	}).OnSubmit(commit)
	in.Key("custom").Label(label).Style(style.Font("monospace"), style.MaxWidth(px(t, 360))).OnFocus(func(focused bool) {
		if !focused {
			commit()
		}
	})
	ui.Dynamic(func() {
		txt := textSig.Get()
		_, err := hotkey.Parse(txt)
		switch {
		case err != nil:
			warnLine(uitext.ParseErrorText(err))
		case r.edited:
			caption(i18n.T("Press Return to use %s.", uitext.HotkeyText(txt)))
		default:
			caption(i18n.T("Modifiers first, then one key or mouse button: Fn, RightCommand, Control+Option+Space, MouseMiddle."))
		}
	})
}

// problemLines are a binding's problems, in the warning colour.
func problemLines(problems []string) {
	for _, p := range problems {
		warnLine(p)
	}
}

// warnLine is a caption in the warning colour, with its icon.
func warnLine(text string) {
	c := ui.Current()
	t := c.Theme()
	k := tok(t)
	ui.Row().Style(style.Gap(px(t, 4)), style.Align(style.Start)).Children(func() {
		ui.Icon(icons.DangerTriangle.Linear).Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.TextColor(k.Warning), style.NoShrink(true), style.Margin(px(t, 1), 0, 0, 0))
		ui.Text(text).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Warning), style.Grow(1), style.MinWidth(0))
	})
}

// trPasteRow is "Paste the last result": its keys only (always a tap).
func (a *app) trPasteRow(problems []string) {
	c := ui.Current()
	t := curTheme(c)
	r := &a.fui(hotkey.Transcribe).paste
	cur := a.prefs.Features.PasteLast.Keys

	ui.Column().Key("tr-paste").Style(style.Gap(px(t, 6))).Children(func() {
		settingRow("tr-paste-row", i18n.T("Paste the last result"), "", func() {
			a.keySelect(hotkey.PasteLast, 0, r, cur, "tr-paste-sel", i18n.T("Keys to paste the last result"))
		})
		if r.custom {
			a.customKeys(r, i18n.T("Custom keys to paste the last result"), a.setPasteLast)
		}
		problemLines(problems)
		a.usedByView(recordedKeys(*r, cur))
	})
}
