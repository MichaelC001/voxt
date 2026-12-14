package main

// The kit's side panels (ui_kit.go): an inline column beside the page when
// it fits, else a drawer under the header.

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// ---- Side panels ----

// pageWidth is the width of the page beside the sidebar (or the rail).
func (a *app) pageWidth() float32 { return a.pageWidthOf(ui.Current()) }

// It reads the window's size: call it in a binding, or in a Dynamic of
// its own (the shell's body asks pageFits).
func (a *app) pageWidthOf(c *ui.Context) float32 {
	return a.pageWidthAt(c.Theme(), c.Size().Get().Width)
}

// pageWidthAt is the page's width in a window w wide.
func (a *app) pageWidthAt(t *ui.Theme, w float32) float32 {
	side := a.sideW
	if a.railMode() {
		side = px(t, railWidth)
	}
	return w - side
}

// A drawer floats over the page below its header. Its scrim is visual
// only: pressing a different row still selects it and dismisses the drawer.
func (a *app) sidePanel(key string, w float32, inline, left bool, label string, st *ui.ScrollState, close func(), fn func()) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	if inline {
		divider := func() { ui.Box().Style(s.Width(1), s.Background(k.Line), s.NoShrink(true)) }
		if !left {
			divider()
		}
		ui.ScrollView().Key(key).TrackScroll(st).Style(s.Width(w), s.NoShrink(true)).Label(label).Children(fn)
		if left {
			divider()
		}
		return
	}
	ui.Overlay(func() {
		size := c.Size()
		area := s.Of(s.Position(s.Absolute), s.Top(titleBarHeight), s.Height(func() float32 { return size.Get().Height - titleBarHeight }))
		veil := ui.Box().Key(key+"-veil").PassThrough(true).Style(area, s.Left(0), s.Width(func() float32 { return size.Get().Width }))
		panel := ui.ScrollView().Key(key + "-drawer").TrackScroll(st).Label(label)
		dir := float32(1)
		if left {
			dir = -1
			panel.Style(s.Left(0), s.Width(func() float32 { return min(w, size.Get().Width-px(t, 48)) }), s.BorderWidth(0, 1, 0, 0))
		} else {
			panel.Style(s.Right(0), s.Width(w), s.BorderWidth(0, 0, 0, 1))
		}
		panel.Style(area, s.Background(k.Bg), s.BorderColor(k.Line), s.Shadow(s.BoxShadow{X: -8 * dir, Blur: 24, Color: s.RGBA(0, 0, 0, .12)}))
		if m := a.dialogTransition(key+"-drawer", 190*time.Millisecond, 120*time.Millisecond); m != nil {
			veil.Style(ui.Animate(m.exit), s.Exit(s.Opacity(0))).MaterialFunc(func() ui.Material { return dialogScrim(paletteDialog, m.enter.Get()) })
			travel := dir * px(t, 16)
			panel.Style(ui.Animate(m.exit), s.Exit(s.Opacity(0), s.X(travel)), s.Dynamic(func() s.Attr {
				v := min(max(m.enter.Get(), 0), 1)
				if c.Preferences().ReduceMotion {
					return s.Opacity(v)
				}
				return s.Of(s.Opacity(min(1, 1.5*v)), s.X((1-v)*travel))
			}))
		} else {
			veil.Material(dialogScrim(paletteDialog, 1))
		}
		if close != nil {
			panel.OnPressOutside(close).OverlayShortcut(0, ui.KeyEscape, close)
		}
		panel.Children(fn)
	})
}

// panelState is a page's side panel (an inspector, a list, a step's
// settings): shown beside the main column when both fit, else hidden and
// opened by its toggle as a drawer over the page.
type panelState struct {
	open, set bool // the toggle's choice, once it was used
	onChange  func()
}

// layout says whether the panel, width wide, fits beside a main column
// of at least minMain (inline), and whether it shows.
func (sp *panelState) layout(a *app, width, minMain float32) (inline, shown bool) {
	sp.onChange = a.bump
	inline = a.pageFits(width + minMain)
	shown = inline
	if sp.set {
		shown = sp.open
	}
	return inline, shown
}

// toggle is the panel's header button (an inspector's toggle): ic on the pressed face while the panel shows.
func (sp *panelState) toggle(ic icons.Icon, shown bool, showTip, hideTip string) {
	tip := showTip
	if shown {
		tip = hideTip
	}
	panelToggle(ic, shown, tip).OnClick(func() {
		sp.open, sp.set = !shown, true
		if sp.onChange != nil {
			sp.onChange()
		}
	})
}

// hide closes the group list from its drawer or keyboard shortcut.
func (sp *panelState) hide() {
	sp.open, sp.set = false, true
	if sp.onChange != nil {
		sp.onChange()
	}
}
