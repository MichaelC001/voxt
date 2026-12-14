package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// popupMotion is a light drop from the anchor, reversed where the panel
// opens above it. MyGo fades in place with system Reduce Motion and skips
// both transitions with DisableAnimations. Check the app's own setting and
// headless mode too: a menu can open in a later frame than app.building.
func (a *app) popupMotion() s.Attr { return a.panelMotion(nil) }

// A popover's open signal survives the rail or Settings being made anew on
// a.rev. Match it so that updating an open panel doesn't replay its Enter.
func (a *app) panelMotion(match any) s.Attr {
	if a.win == nil || a.prefs.Appearance.ReduceMotion {
		return s.Of()
	}
	return s.Of(
		s.Enter(s.Opacity(0), s.Scale(0.98), s.Y(-4)),
		s.Exit(s.Opacity(0), s.Scale(0.99), s.Y(-2)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
			ExitDuration: 100 * time.Millisecond,
			Opacity:      true,
			Pose:         true,
			Flip:         true,
			Match:        match,
		}),
	)
}

// popupMenu styles only a menu drawn in the window; system menus keep
// their platform presentation and behaviour.
func (a *app) popupMenu(build func(*ui.Menu)) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.Style(a.popupMotion())
		build(m)
	}
}
