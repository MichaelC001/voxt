package main

// The rows and titles every settings section and settings-like page builds
// from (shell_settings.go): a setting's row with its ⓘ, a row with a note
// under it, and section titles (with a tip, with an add button).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// settingRow is a setting: its name, a ⓘ telling what it does (desc, ""
// for none) and its control on the right (formRow in ui_layout.go).
func settingRow(key, title, desc string, control func()) {
	formRow(key, title, desc, control)
}

// These rows return the control for Disabled and handlers. MyGo runs
// chained OnChange handlers in order: the form field is updated first.
func buttonRow(key, title, desc, action string) ui.Element {
	var button ui.Element
	settingRow(key, title, desc, func() {
		button = uiButton(action).Key(key)
	})
	return button
}

func (a *app) segmentRow(key, title, desc string, field *int, labels ...string) ui.Element {
	var control ui.Element
	settingRow(key, title, desc, func() {
		sig := bindSig(a, field)
		control = uiSegmented(sig, labels...).Key(key + "-seg").Label(title).OnChange(func() {
			*field = sig.Peek()
		})
	})
	return control
}

func (a *app) switchRow(key, title, desc string, field *bool, set func(*settings.Settings, bool)) ui.Element {
	var control ui.Element
	settingRow(key, title, desc, func() {
		control = a.settingSwitch(field, set).Key(key + "-switch").Label(title)
	})
	return control
}

func (a *app) settingSwitch(field *bool, set func(*settings.Settings, bool)) ui.Element {
	return a.settingToggle(ui.Switch, field, set)
}

// Both switches and checkboxes update the form immediately. A nil set
// edits only the form, e.g. until the dialog is saved. Keep set free of UI
// state: updateSettings also runs it in the background with the captured value.
func (a *app) settingToggle(widget func(*ui.Signal[bool], string) ui.Element, field *bool, set func(*settings.Settings, bool)) ui.Element {
	sig := bindSig(a, field)
	return widget(sig, "").OnChange(func() {
		on := sig.Peek()
		*field = on
		if set != nil {
			a.updateSettings(func(s *settings.Settings) { set(s, on) })
		}
	})
}

// settingRowNote is a setting whose description is a state to read at
// once (a path, what is missing, a version): it shows under the name.
func settingRowNote(key, title, note string, control func()) {
	settingRowNoteTip(key, title, "", note, control)
}

// settingRowNoteTip is settingRowNote with a ⓘ beside the name telling
// what the setting does (tip, "" for none).
func settingRowNoteTip(key, title, tip, note string, control func()) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Key(key).Style(s.Wrap(true), s.GapX(px(t, sp4)), s.GapY(px(t, 6)), s.Align(s.Center), s.MinHeight(px(t, 32))).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(px(t, 200)), s.MinWidth(px(t, 140)), s.Gap(px(t, 2))).Children(func() {
			if tip == "" {
				ui.Text(title)
			} else {
				ui.Row().Style(s.Gap(px(t, 6)), s.Align(s.Start)).Children(func() {
					labelTip(ui.Text(title).Style(s.MinWidth(0)), title, t.FontSize, 400, tip)
				})
			}
			if note != "" {
				caption(note).Selectable()
			}
		})
		ui.Row().Style(s.Wrap(true), s.Gap(px(t, sp2)), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(control)
	})
}

// sectionTitle heads a group of settings.
func sectionTitle(title string) {
	c := ui.Current()
	t := curTheme(c)
	sectionTitleText(title).Style(s.Margin(px(t, sp2), 0, 0, 0))
}

func sectionTitleText(title string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	return ui.Text(title).Style(s.FontSize(px(t, fsCaption)), s.FontWeight(600), s.TextColor(tok(t).Text2))
}

// sectionTitleTip is sectionTitle with a ⓘ beside it: the margin goes on
// the row, so the title and the ⓘ share one centre line.
func sectionTitleTip(title, tip string) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Style(s.Gap(px(t, 6)), s.Align(s.Start), s.Margin(px(t, sp2), 0, 0, 0)).Children(func() {
		labelTip(sectionTitleText(title), title, px(t, fsCaption), 600, tip)
	})
}

// sectionTitleAdd is sectionTitleTip with a small Add button on the
// right of its row, for a card of items below it (App enhancement's apps), so
// the card holds only its items. It reports a click.
func sectionTitleAdd(key, title, tip, add string, onClick func()) {
	sectionTitleAction(key, title, tip, icons.Add, add, onClick)
}

// sectionTitleAction is sectionTitleTip with a small button on the right
// of its row (rowEndButton), for what the section below it can do.
func sectionTitleAction(key, title, tip string, ic icons.Icon, label string, onClick func()) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Style(s.Gap(px(t, 6)), s.Align(s.Center), s.Margin(px(t, sp2), 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Gap(px(t, 6)), s.Align(s.Start), s.NoShrink(true)).Children(func() {
			labelTip(sectionTitleText(title).Style(s.SingleLine(true), s.NoShrink(true)), title, px(t, fsCaption), 600, tip).Style(s.NoShrink(true))
		})
		ui.Spacer()
		rowEndButton(ic, label).Key(key).OnClick(onClick)
	})
}

// rowEndButton is a quietButton at the end of a title's row over a card.
//
// The row is as wide as the card. As the title starts on the card's left
// edge, the button's label ends on its right edge: the button's right
// padding and hairline hang past it (its hover face shows in the page's
// margin). Its height past the ⓘ's 18 hangs out above and below, so the
// row stands as tall as sectionTitleTip's and the title does not move.
func rowEndButton(ic icons.Icon, label string) ui.Element {
	t := curTheme(ui.Current())
	return quietButton(ic, label).Style(s.Margin(px(t, -3.5), -titleAddHang(t), px(t, -3.5), 0))
}

// titleAddHang is how far rowEndButton hangs past the card's
// right edge: quietButton's right padding and its hairline.
func titleAddHang(t *ui.Theme) float32 { return px(t, 10) + 1 }
