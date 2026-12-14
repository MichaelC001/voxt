package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The shell rebuilds Router.View on a revision (even a navigation), so
// the router never sees the previous page. Keep the fade on the window,
// not the page. LiveOpacity paints only the new content, without keeping a
// second tree or rebuilding controls (and losing focus) on every frame.
type pageFades struct {
	page, pageTab, settings, settingsTab, setup pageFade
}

type pageFade struct {
	key     string
	opacity *ui.Animated
}

func (m *pageFades) mount() {
	for _, f := range []*pageFade{&m.page, &m.pageTab, &m.settings, &m.settingsTab, &m.setup} {
		*f = pageFade{opacity: ui.NewAnimated(1, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})}
	}
}

// A dialog opening or a new parent page already has its own entrance.
// Forget its previous tab, including a fade interrupted by navigation.
func (f *pageFade) route(r *ui.Route, tab *pageFade) {
	path := r.Path()
	if f.key != path {
		tab.reset()
	}
	r.Page().Style(f.show(path))
}

func (f *pageFade) reset() {
	if f.key != "" {
		f.key = ""
		f.opacity.Jump(1)
	}
}

func (f *pageFade) show(key string) s.Attr {
	if ui.Current().Instant() {
		f.opacity.Jump(1)
	} else if f.key != "" && f.key != key {
		// Leave the incoming content visible even on rapid switches.
		// Animated also snaps to its target for system Reduce Motion.
		f.opacity.Jump(0.25)
		f.opacity.Set(1)
	}
	f.key = key
	return ui.LiveOpacity(f.opacity)
}
