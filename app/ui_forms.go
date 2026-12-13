package main

// The kit's forms and dialogs (ui_kit.go): segmented controls, the
// dialog frame and modals.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// segmentedFit is ui.Segmented as wide as its segments, for a form's
// column: there a plain Segmented stretches across, its segments keeping
// their width and leaving the rest of the track empty.
func segmentedFit(selected *ui.Signal[int], labels ...string) ui.Element {
	return ui.Segmented(selected, labels...).Style(style.AlignSelf(style.Start))
}

// segmentedSome is ui.Segmented (as wide as its segments, as
// segmentedFit) whose segments may be off: off[i] true greys segment i
// out, and tips[i] ("" for none) says why, as its tooltip.
func segmentedSome(selected *ui.Signal[int], labels []string, off []bool, tips []string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	parts := ui.SegmentedBase(selected)
	tr := parts.Group.Style(
		style.AlignSelf(style.Start),
		style.NoShrink(true),
		style.Align(style.Stretch),
		style.Padding(t.Space(0.5)),
		style.Gap(t.Space(0.5)),
		style.Radius(t.Radius),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
	)
	tr.Children(func() {
		for i, label := range labels {
			idx := i
			dis := idx < len(off) && off[idx]
			seg := parts.Segment().Style(
				style.Padding(t.Space(1), t.Space(3)),
				style.Radius(nestedRadius(t.Radius, t.Space(0.5))),
				style.Align(style.Center),
				style.Justify(style.Center),
			).Label(label)
			if dis {
				seg.Disabled(true)
			}
			if idx < len(tips) && tips[idx] != "" {
				seg.Tooltip(tips[idx])
			}
			if !dis {
				seg.Style(
					style.Hover(style.Background(style.Palette.SurfaceHover)),
					style.Pressed(style.Background(style.Palette.SurfacePressed)),
					style.Dynamic(func() style.Attr {
						if selected.Get() != idx {
							return style.Attr{}
						}
						face := style.Palette.Background
						if c.Theme().Dark {
							face = style.Palette.SurfacePressed
						}
						return style.Of(
							style.Background(face),
							style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: style.RGBA(0, 0, 0, 0.12)}),
						)
					}),
				)
			}
			seg.Children(func() {
				tx := ui.Text(label).Style(style.SingleLine(true))
				if dis {
					tx.Style(style.TextColor(tok(t).Text3))
				}
			})
		}
	})
	return tr
}

// dialogFrame is a dialog in the look of the Settings dialog: a panel
// over the dimmed page, at most width wide and as tall as its content up
// to the window's height less margins, with a title row (title, a
// caption under it, "" for none, and ×), body in a scroll, and footer
// (the dialog's actions: one primaryButton at most) pinned under a
// hairline. Escape, a click beside it or × close it (open.Set(false)).
func dialogFrame(key string, open *ui.Signal[bool], title, sub string, width float32, body, footer func()) {
	c := ui.Current()
	size := c.Size()
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		t := curTheme(c)
		k := tok(t)
		margin := px(t, sp6)
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.32)))
		panel.Key(key).Style(
			style.Width(func() float32 { return min(size.Get().Width-2*margin, width) }),
			style.MaxHeight(func() float32 { return size.Get().Height - 2*margin }),
			style.Radius(px(t, radiusDialog)),
			style.Background(k.Bg),
			style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 48, Color: style.RGBA(0, 0, 0, 0.28)}),
		).Label(title)
		ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Padding(px(t, sp4), px(t, sp3), px(t, sp2), px(t, sp6)), style.Gap(px(t, sp2))).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
					sectionHeading(title)
					if sub != "" {
						truncText(sub).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2))
					}
				})
				iconButton(icons.Close, i18n.T("Close")).Key("close").OnClick(func() {
					open.Set(false)
				})
			})
			ui.ScrollView().Key(key+"-body").Style(style.Grow(1), style.Shrink(1), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Padding(px(t, sp2), px(t, sp6), px(t, sp4)), style.Gap(px(t, sp2))).Children(body)
			})
			ui.Box().Style(style.Height(1), style.Background(k.Line), style.NoShrink(true))
			ui.Row().Key(key+"-footer").Style(style.NoShrink(true), style.Align(style.Center), style.Padding(px(t, sp3), px(t, sp6)), style.Gap(px(t, sp2))).Children(footer)
		})
	})
}

// modal is a confirmation (ui.Modal's look: fn's elements in a padded
// column over the dimmed window), rounded as the dialogs are
// (radiusDialog; ui.Modal's is MyGo's own). Escape or a click beside it
// close it (open.Set(false)).
func modal(open *ui.Signal[bool], fn func()) {
	c := ui.Current()
	size := c.Size()
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		t := curTheme(c)
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.4)))
		panel.Style(
			style.Padding(t.Space(5)),
			style.Gap(t.Space(3)),
			style.Radius(px(t, radiusDialog)),
			style.Background(style.Palette.Background),
			style.MaxWidth(func() float32 { return size.Get().Width - t.Space(10) }),
			style.MaxHeight(func() float32 { return size.Get().Height - t.Space(10) }),
			style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 30, Color: style.RGBA(0, 0, 0, 0.3)}),
		)
		fn()
	})
}
