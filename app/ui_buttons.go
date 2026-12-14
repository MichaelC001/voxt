package main

// The kit's buttons by rank (ui_kit.go): primary, record, secondary and
// ghost buttons, menus that drop down, icon buttons and toggles, the "⋯"
// menu, and the play buttons.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// ---- Buttons by rank ----

// labelIcon is the size of an icon beside a button's label: no taller than
// the label's line (13 pt is a 15.3 DIP line on the Mac), so a button with
// an icon stands as tall as one without.
func labelIcon(t *ui.Theme) float32 { return t.FontSize * 1.15 }

// primaryButton is the view's one core action (Generate, Export, Start):
// MyGo's primary button in ink, near-black (near-white in the dark).
//
//	if primaryButton(c.Key("generate"), i18n.T("Generate")).Disabled(!ok).Clicked() { … }
func primaryButton(label string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	// ThemeScope, not Themed: Themed is a box painted with the theme's
	// Background around the button (a square of the page's colour on a
	// card), and the caller's Style would go to the button inside it.
	var b ui.Element
	ui.ThemeScope(inkTheme(t), func() {
		b = ui.PrimaryButton(label).Style(s.BorderWidth(1), s.BorderColor(s.Transparent)) // as tall as ui.Button, which has a hairline
	})
	return b
}

// primaryIconButton is primaryButton with an icon before its label.
func primaryIconButton(ic icons.Icon, label string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	var b ui.Element
	ui.ThemeScope(inkTheme(t), func() {
		b = ui.PrimaryButton("").Style(s.BorderWidth(1), s.BorderColor(s.Transparent)) // as tall as ui.Button
		b.Children(func() {
			ui.Icon(ic.Linear).Style(s.Width(labelIcon(t)), s.Height(labelIcon(t)))
			ui.Text(label).Style(s.SingleLine(true))
		})
	})
	return b
}

// recordButton is a record or destructive action (Record, Stop
// recording, Erase…): MyGo's primary button in the red-orange.
func recordButton(label string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	rec := *t
	rec.Accent, rec.AccentText = k.Record, s.Hex("#ffffff")
	rec.AccentHover, rec.AccentPressed = k.Record.Mix(s.Hex("#000000"), 0.1), k.Record.Mix(s.Hex("#000000"), 0.2)
	var b ui.Element
	ui.ThemeScope(&rec, func() {
		b = ui.PrimaryButton(label).Style(s.BorderWidth(1), s.BorderColor(s.Transparent)) // as tall as ui.Button
	})
	return b
}

// secondaryIconButton is a secondary button (ui.Button's look) with an
// icon before its label.
func secondaryIconButton(ic icons.Icon, label string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	b := ui.Button("")
	b.Children(func() {
		ui.Icon(ic.Linear).Style(s.Width(labelIcon(t)), s.Height(labelIcon(t)))
		ui.Text(label).Style(s.SingleLine(true))
	})
	return b
}

// ghostButton is a quiet action: no face until the pointer is on it.
func ghostButton(label string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	b := ghostBase().Style(s.Padding(t.Space(1.5), t.Space(2.5)))
	b.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
	return b
}

// ghostIconButton is a ghost button with an icon before its label.
func ghostIconButton(ic icons.Icon, label string) ui.Element {
	c := ui.Current()
	return ghostIconButtonSized(ic, label, labelIcon(c.Theme()))
}

// ghostIconButtonSized is ghostIconButton with its icon at size: smaller
// for glyphs that fill their box (Play, Stop).
func ghostIconButtonSized(ic icons.Icon, label string, size float32) ui.Element {
	c := ui.Current()
	t := c.Theme()
	b := ghostBase().Style(s.Padding(t.Space(1.5), t.Space(2.5)), s.Gap(t.Space(1.5)))
	b.Children(func() {
		ui.Icon(ic.Linear).Style(s.Width(size), s.Height(size), s.TextColor(tok(t).Text2))
		ui.Text(label).Style(s.SingleLine(true))
	})
	return b
}

// dropButton is a ghost button that opens a menu or a popover: its icon,
// its label and a chevron. Its label names it.
func dropButton(ic icons.Icon, label string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	b := ghostBase().Style(s.Padding(t.Space(1.5), t.Space(2)), s.Gap(t.Space(1.5)), s.MinWidth(0), s.Shrink(1)).Label(label)
	b.Children(func() {
		ui.Icon(ic.Linear).Style(s.Width(labelIcon(t)), s.Height(labelIcon(t)), s.TextColor(k.Text2))
		ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		ui.Icon(icons.AltArrowDown.Linear).Style(s.Width(px(t, 12)), s.Height(px(t, 12)), s.TextColor(k.Text3))
	})
	return b
}

// quietButton is a small ghost action in a row of text (Copy, Add):
// quiet type and colour, so the row keeps its height when it appears.
func quietButton(ic icons.Icon, label string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	k := tok(t)
	b := ghostBase().Style(s.Padding(px(t, 4), px(t, 10), px(t, 4), px(t, 8)), s.Gap(px(t, sp1)), s.Align(s.Center), s.NoShrink(true)).Label(label)
	b.Children(func() {
		ui.Icon(ic.Linear).Style(s.Width(px(t, 12)), s.Height(px(t, 12)), s.TextColor(k.Text3))
		ui.Text(label).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text2), s.SingleLine(true))
	})
	return b
}

// ghostBase is the face of ghost and icon buttons.
func ghostBase() ui.Element {
	c := ui.Current()
	t := c.Theme()
	k := tok(t)
	// A clear hairline: ghost buttons stand as tall as ui.Button (which
	// has a visible one) and line up beside it.
	return ui.ButtonBase().Style(
		s.Radius(px(t, radiusControl)),
		s.TextColor(k.Text),
		s.BorderWidth(1),
		s.BorderColor(s.Transparent),
		s.Hover(s.Background(k.Hover)),
		s.Pressed(s.Background(k.Pressed)),
	)
}

// iconButton is a square ghost button showing only an icon; tip names it
// (for the tooltip, assistive technology and tests).
//
//	iconButton(icons.Close, i18n.T("Close")).Key("close").OnClick(func() { … })
func iconButton(ic icons.Icon, tip string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	k := tok(t)
	b := ghostBase().Style(
		s.Width(px(t, 28)), s.Height(px(t, 28)),
		s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(k.Text2),
		s.Hover(s.TextColor(k.Text)),
	).Label(tip).Tooltip(tip)
	b.Children(func() {
		ui.Icon(ic.Linear).Style(s.Width(px(t, 16)), s.Height(px(t, 16)))
	})
	return b
}

// panelToggle is the header button that shows or hides a side panel
// (an inspector, a page's list): its icon (panel-left or
// panel-right, the side of the panel) on the pressed face while the
// panel shows.
func panelToggle(ic icons.Icon, shown bool, tip string) ui.Element {
	c := ui.Current()
	b := iconButton(ic, tip).Checked(shown)
	if shown {
		b.Style(s.Background(tok(c.Theme()).Pressed))
	}
	return b
}

// moreMenu is the "⋯" overflow menu of a view, a card or a row: the
// secondary actions that do not need a button of their own.
//
//	a.moreMenu("", func(m *ui.Menu) {
//		m.Item(i18n.T("Show in Finder")).OnClick(func() { … })
//	}).Key("entry-more")
func (a *app) moreMenu(tip string, build func(m *ui.Menu)) ui.Element {
	if tip == "" {
		tip = i18n.T("More actions")
	}
	return iconButton(icons.MenuDots, tip).Menu(a.popupMenu(build))
}

// playButton is the round ink play button of a recording: Pause
// (or Stop, with stop) while it plays. size is in DIPs at 100 %.
func playButton(playing, stop bool, size float32) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	label, ic := i18n.T("Play"), icons.Play
	if playing {
		label, ic = i18n.T("Pause"), icons.Pause
		if stop {
			label, ic = i18n.T("Stop"), icons.Stop
		}
	}
	b := ui.ButtonBase().Style(
		s.Width(px(t, size)), s.Height(px(t, size)),
		s.Radius(px(t, radiusPill)),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(k.Ink),
		s.Hover(s.Background(k.InkHover)),
		s.Pressed(s.Background(k.InkPressed)),
	).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(ic.Bold).Style(s.Width(px(t, size*0.44)), s.Height(px(t, size*0.44)), s.TextColor(k.OnInk))
	})
	return b
}
