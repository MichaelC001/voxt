package main

// The kit's layout (ui_kit.go): the page header, cards, collapsible
// sections, the Advanced fold, form rows, search fields, empty states.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// ---- Layout ----

// pageHeader is a page's title bar, which drags the window: its title,
// then on the right what trailing builds (the page's one primary action,
// icon buttons, moreMenu).
// headerInset is the room page titles leave on their left for the window
// controls: set each frame by sidebarFrame, non-zero beside the icon rail.
var headerInset float32

func pageHeader(title string, trailing func()) { pageHeaderTip(title, "", trailing) }

// pageHeaderTip is pageHeader with a ⓘ after the title telling what the
// page is for (tip, "" for none): the place for a page's description,
// instead of a paragraph under the title.
func pageHeaderTip(title, tip string, trailing func()) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Style(s.Height(titleBarHeight), s.NoShrink(true), s.Align(s.Center), s.Padding(0, px(t, sp4), 0, px(t, sp6)+headerInset), s.Gap(px(t, sp2))).DragWindow().Children(func() {
		heading := func() ui.Element {
			return ui.Text(title).Style(s.FontSize(px(t, fsTitle)), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		}
		if tip == "" {
			heading().Style(s.Grow(1))
		} else {
			ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Start), s.MinWidth(0)).Children(func() {
				tm, im := tipMargins(t, title, px(t, fsTitle), 600)
				heading().Style(s.Margin(tm, 0, 0, 0))
				infoTip(tip).Key("page-tip").Style(s.NoShrink(true), s.Margin(im, 0, 0, 0))
			})
			ui.Box().Style(s.Grow(1))
		}
		if trailing != nil {
			trailing()
		}
	})
}

// card is a flat card: the page's background inside a hairline border,
// rounded by radiusCard. Give it children.
func card() ui.Element {
	c := ui.Current()
	t := curTheme(c)
	return ui.Column().Style(s.Padding(px(t, sp4)), s.Gap(px(t, sp3)), s.Radius(px(t, radiusCard)), s.BorderWidth(1), s.BorderColor(tok(t).Line))
}

// fillCard is a flat card on the subtle grey fill, without a border.
func fillCard() ui.Element {
	c := ui.Current()
	t := curTheme(c)
	return ui.Column().Style(s.Padding(px(t, sp4)), s.Gap(px(t, sp3)), s.Radius(px(t, radiusCard)), s.Background(tok(t).Subtle))
}

// foldSection owns the common trigger, animated chevron and panel.
// Its header decides which text should shrink first.
func foldSection(title string, open *ui.Signal[bool], header, body func()) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	root := ui.Column().Style(s.NoShrink(true))
	root.Children(func() {
		parts := ui.CollapsibleBase(open)
		tr := parts.Trigger.Style(
			s.Gap(px(t, sp2)),
			s.Align(s.Center),
			s.Padding(px(t, 6), px(t, 4)),
			s.Radius(px(t, radiusControl)),
			s.Hover(s.Background(k.Hover)),
		).Label(title)
		tr.Children(func() {
			ui.Icon(icons.AltArrowRight.Linear).Style(
				s.Width(px(t, 14)), s.Height(px(t, 14)),
				s.TextColor(k.Text2),
				s.Rotate(func() float32 {
					if open.Get() {
						return 90
					}
					return 0
				}),
			)
			header()
		})
		parts.Panel(func(p ui.Element) {
			p.Style(s.Gap(px(t, sp3)), s.Padding(px(t, sp2), px(t, 4), px(t, 4)))
			body()
		})
	})
	return root
}

// collapsible is a section that folds: a header row (chevron, title, and
// what trailing adds on the right, as a summary) that opens and closes
// it, and fn below it while open.
func collapsible(title string, open *ui.Signal[bool], trailing, fn func()) ui.Element {
	return foldSection(title, open, func() {
		ui.Text(title).Style(s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1))
		if trailing != nil {
			trailing()
		}
	}, fn)
}

// advanced is the fold a page keeps its less used settings in (Inboxly's
// kit.Advanced): titled Advanced, closed until opened (open, kept for the
// run only); while closed its header says in a quiet line what the
// settings in it are now (summary, "" for nothing), cut when short.
func advanced(open *ui.Signal[bool], summary string, body func()) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	title := i18n.T("Advanced")
	return foldSection(title, open, func() {
		// The title keeps its room; the summary is cut first.
		ui.Text(title).Style(s.FontWeight(600), s.SingleLine(true), s.NoShrink(true))
		ui.Show(func() bool { return !open.Get() && summary != "" }, func() {
			truncText(summary).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text3), s.Shrink(1), s.Grow(1))
		}, func() {
			ui.Box().Style(s.Grow(1))
		})
	}, body)
}

// summary joins an Advanced summary's parts with " · ", leaving out the
// empty ones.
func summary(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += " · "
		}
		out += p
	}
	return out
}

// onOff is a switch in a summary: its name and its state.
func onOff(name string, on bool) string {
	v := i18n.T("Off")
	if on {
		v = i18n.T("On")
	}
	return i18n.T("%s: %s", name, v)
}

// formRow is a setting: its name, a ⓘ with what it does (info, "" for
// none), and its control on the right.
func formRow(key, title, info string, control func()) {
	c := ui.Current()
	t := curTheme(c)
	// The control goes under the name when both do not fit on a line.
	ui.Row().Key(key).Style(s.Wrap(true), s.GapX(px(t, sp4)), s.GapY(px(t, 6)), s.Align(s.Center), s.MinHeight(px(t, 32))).Children(func() {
		ui.Row().Style(s.Grow(1), s.Basis(px(t, 160)), s.MinWidth(px(t, 120)), s.Gap(px(t, 6)), s.Align(s.Start)).Children(func() {
			labelTip(ui.Text(title).Style(s.MinWidth(0)), title, t.FontSize, 400, info)
		})
		ui.Row().Style(s.Wrap(true), s.Gap(px(t, sp2)), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(control)
	})
}

// fieldInfo is a labelled control with a ⓘ beside its label.
func fieldInfo(label, info string, control func()) {
	c := ui.Current()
	t := curTheme(c)
	ui.Column().Style(s.Gap(px(t, 6))).Children(func() {
		ui.Row().Style(s.Gap(px(t, 6)), s.Align(s.Start)).Children(func() {
			labelTip(ui.Text(label).Style(s.MinWidth(0)), label, t.FontSize, 400, info)
		})
		control()
	})
}

// searchField is a text input with a magnifier before its text. It is
// as wide as its row allows, up to maxW (0: no limit); the input is
// returned for OnChange, Label…
func searchField(key string, value *ui.Signal[string], placeholder string, maxW float32) *ui.TextInputElement {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	var in *ui.TextInputElement
	box := ui.Row().Key(key+"-box").Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(px(t, 120)), s.Align(s.Stretch))
	if maxW > 0 {
		box.Style(s.MaxWidth(maxW))
	}
	box.Children(func() {
		in = uiTextInput(value).Placeholder(placeholder)
		in.Key(key).Label(placeholder).Style(s.Grow(1), s.MinWidth(0), s.Padding(t.Space(1.5), t.Space(2.5), t.Space(1.5), px(t, 30)))
		ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(px(t, 30)), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
			ui.Icon(icons.Magnifer.Linear).Style(s.Width(px(t, 14)), s.Height(px(t, 14)), s.TextColor(k.Text3))
		})
	})
	return in
}

// emptyState is a page's or a list's empty state: a large icon, a title,
// a line of text and actions (one primary at most).
func emptyState(ic icons.Icon, title, body string, actions func()) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	return ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(px(t, sp2)), s.Padding(px(t, sp6))).Children(func() {
		ui.Icon(ic.Linear).Style(s.Width(px(t, 36)), s.Height(px(t, 36)), s.TextColor(k.Text3))
		ui.Text(title).Style(s.FontSize(px(t, fsSection)), s.FontWeight(600), s.TextAlign(s.Center))
		if body != "" {
			ui.Text(body).Style(s.TextColor(k.Text2), s.TextAlign(s.Center), s.MaxWidth(px(t, 420)))
		}
		if actions != nil {
			ui.Row().Style(s.Gap(px(t, sp2)), s.Wrap(true), s.Justify(s.Center), s.Margin(px(t, sp2), 0, 0)).Children(actions)
		}
	})
}
