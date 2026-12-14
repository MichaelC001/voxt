package main

// Settings → Shortcuts (/settings/shortcuts): every global shortcut
// in one table (Transcribe's, Translate's and Rewrite's, and Paste the
// last result), with their trigger and what hotkey.Check finds wrong:
// clashes, keys macOS uses, keys that need Accessibility while the event
// tap is missing, keys another ActNow app uses too; over it the presets
// (hotkey.Presets), which set the three features' at once. A row opens its
// feature's page, where it changes. Under it, Escape and the voice end
// command (settings_recording.go).

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// featurePath is the page a shortcut changes on.
func featurePath(feature string) string {
	switch feature {
	case hotkey.Translate:
		return "/translate"
	case hotkey.Rewrite:
		return "/rewrite"
	}
	return "/transcribe" // Transcribe, and Paste the last result
}

// shortcutsSettings is the Shortcuts section of the settings dialog.
func (a *app) shortcutsSettings() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	a.presetRow("sc-preset")
	caption(i18n.T("Click a row to change it on its feature's page."))
	a.shortcutNotice("sc")
	f := a.prefs.Features
	keysW := px(t, 96)
	card().Style(style.Gap(0), style.Padding(px(t, sp2))).Children(func() {
		// The head.
		ui.Row().Style(style.Gap(px(t, sp2)), style.Padding(px(t, sp1), px(t, sp2)), style.Align(style.Center)).Children(func() {
			head := func(s string) ui.Element {
				return ui.Text(s).Style(style.FontSize(px(t, fsMicro)), style.FontWeight(600), style.TextColor(k.Text3), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			}
			head(i18n.T("Feature")).Style(style.Grow(1))
			head(i18n.T("Shortcut")).Style(style.Width(keysW), style.Shrink(0))
			ui.Box().Style(style.Width(px(t, shortcutMarksW+14+sp2)), style.NoShrink(true)) // the marks and the chevron
		})
		problems := uitext.HotkeyProblems(f)
		for _, feat := range hotkey.AllFeatures {
			hs := hotkey.HotkeysOf(f, feat)

			if len(hs) == 0 {
				a.shortcutRow(feat, 0, nil, nil, keysW)
				continue
			}
			for i := range hs {
				// The other ActNow apps on the same keys (settings_shortcuts_family.go).
				lines := append(problems[feat][i], a.conflictLines(feat, i)...)
				a.shortcutRow(feat, i, &hs[i], lines, keysW)
			}
		}
	})
	a.recordingSettings() // settings_recording.go
}

// shortcutMarksW is the room of a row's marks (Accessibility, a problem).
const shortcutMarksW = 16 + sp2 + 16

// shortcutRow is a row of the table: feature's i-th shortcut h (nil: it
// has none), its keys over its trigger, its problems under it; a click
// opens the feature's page.
func (a *app) shortcutRow(feature string, i int, h *settings.Hotkey, problems []string, keysW float32) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	title := uitext.FeatureTitle(feature)
	keys := i18n.T("None")
	if h != nil {
		keys = uitext.HotkeyText(h.Keys)
	}
	b := ui.ButtonBase().Key("sc-"+feature+"-"+itoa(i)).Style(
		style.Padding(px(t, 6), px(t, sp2)),
		style.Radius(px(t, radiusControl)),
		style.Align(style.Stretch),
		style.Hover(style.Background(k.Hover)),
	).Label(title + " " + keys).Tooltip(i18n.T("Change on the %s page", pageTitle(featurePath(feature))))
	b.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 4))).Children(func() {
			ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
				ic := kindIcon(featureKind(feature))
				if feature == hotkey.PasteLast {
					ic = icons.Copy
				}
				ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					if i == 0 {
						ui.Icon(ic.Linear).Style(style.Width(px(t, 16)), style.Height(px(t, 16)), style.TextColor(k.Text2), style.NoShrink(true))
						truncText(title)
					}
				})
				ui.Column().Style(style.Width(keysW), style.NoShrink(true), style.Gap(px(t, 2)), style.Align(style.Start)).Children(func() {
					if h == nil {
						ui.Text(keys).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text3), style.SingleLine(true))
						return
					}
					kbd(keys).Style(style.MinWidth(0), style.Ellipsis("…")) // shell_commands_view.go
					trig := uitext.TriggerText(h.Trigger)
					if feature == hotkey.PasteLast {
						trig = uitext.TriggerText(settings.TriggerTap) // always a tap
					}
					ui.Text(trig).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text2), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				})
				ui.Row().Style(style.Width(px(t, shortcutMarksW)), style.NoShrink(true), style.Gap(px(t, sp2)), style.Justify(style.End)).Children(func() {
					if h != nil {
						a.shortcutMark(*h)
					}
					if len(problems) > 0 {
						iconMark(icons.DangerTriangle, k.Warning, strings.Join(problems, "\n"))
					}
				})
				ui.Icon(icons.AltArrowRight.Linear).Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.TextColor(k.Text3), style.NoShrink(true))
			})
			if len(problems) > 0 {
				ui.Column().Style(style.Padding(0, 0, 0, px(t, 16+sp2)), style.Gap(px(t, 2))).Children(func() {
					problemLines(problems) // feature_keys_view.go
				})
			}
		})
	})
	b.OnClick(func() {
		a.navigate(featurePath(feature))
	})
}

// presetRow is the shortcut presets' select (Settings → Shortcuts, the
// setup guide): the one the shortcuts are, "Custom" when none (offered
// only then). Choosing one replaces the three features' shortcuts.
func (a *app) presetRow(key string) {
	c := ui.Current()
	t := curTheme(c)
	cur := hotkey.PresetOf(a.prefs.Features)
	opts, ids := presetOptions(cur)
	a.presetSel = uitext.PresetText(cur)
	help := i18n.T("Replaces the three features' shortcuts. Mouse middle: click to transcribe, double-click to rewrite.")
	settingRow(key, i18n.T("Preset"), help, func() {
		sig := bindSig(a, &a.presetSel)
		ui.Select(sig, opts).Key(key + "-sel").Label(i18n.T("Shortcut preset")).Style(style.Width(px(t, 200))).OnChange(func() {
			a.presetSel = sig.Peek()
			if i := slices.Index(opts, a.presetSel); i >= 0 {
				a.choosePreset(ids[i])
			}
		})
	})
}

// presetOptions are the select's labels and their presets: every preset,
// and Custom when cur is.
func presetOptions(cur string) (opts, ids []string) {
	for _, p := range hotkey.Presets {
		opts, ids = append(opts, uitext.PresetText(p.ID)), append(ids, p.ID)
	}
	if cur == hotkey.PresetCustom {
		opts, ids = append(opts, uitext.PresetText(cur)), append(ids, cur)
	}
	return opts, ids
}

// choosePreset sets the three features' shortcuts to preset id's
// (Custom changes nothing).
func (a *app) choosePreset(id string) {
	if id == hotkey.PresetCustom {
		return
	}
	a.updateSettings(func(s *settings.Settings) { hotkey.ApplyPreset(&s.Features, id) })
}

func (a *app) shortcutNotice(p string) {
	if !a.hotkeys.Installed {
		notice(p+"-no-tap", noticeWarn,
			i18n.T("Without Accessibility, only plain key combos work."),
			i18n.T("fn, a single modifier, mouse buttons, double taps and long presses need Accessibility; ⌃⌥⇧⌘ with a key works without it."), func() {
				ui.Button(i18n.T("Open Permissions")).Key(p + "-open-perms").OnClick(func() {
					a.navigate("/settings/permissions")
				})
			}, nil)
	}
}

func (a *app) shortcutMark(h settings.Hotkey) {
	if hotkey.NeedsTap(h) {
		k := tok(curTheme(ui.Current()))
		col := k.Text3
		if !a.hotkeys.Installed {
			col = k.Warning
		}
		iconMark(icons.Accessibility, col, i18n.T("Works only while VoxtMini may use Accessibility."))
	}
}
