package main

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The command palette stays a little closer to the page than a dialog.
type dialogKind int

const (
	standardDialog dialogKind = iota
	paletteDialog
)

type scrim struct {
	kind     dialogKind
	strength float32
}

// dialogScrim brings in the blur and the black veil together. Applying
// opacity to the whole backdrop would also fade the panel it contains.
func dialogScrim(kind dialogKind, progress float32) ui.Material {
	left := 1 - min(max(progress, 0), 1)
	return scrim{kind, 1 - left*left}
}

func (m scrim) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	blur, dim, solid := float32(8), float32(.38), float32(.52)
	if m.kind == paletteDialog {
		blur, dim, solid = 5, .24, .34
		if p.Theme().Dark {
			dim, solid = .36, .48
		}
	} else if p.Theme().Dark {
		dim, solid = .54, .70
	}
	if p.Preferences().ReduceTransparency {
		dim = solid
	} else if radius := blur * m.strength; radius >= .25 {
		glass.Blur{Radius: radius}.PaintMaterial(p, box, radii)
	}
	p.FillRadii(box, radii, s.RGBA(0, 0, 0, dim*m.strength))
}

// DialogBase owns dismissal, focus and input. Its exit ghost can still
// paint while the page (or a dialog underneath this one) takes input.
func (a *app) dialogOverlay(key string, open *ui.Signal[bool], kind dialogKind, fn func(backdrop, panel ui.Element)) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		panel.Key(key)
		a.animateDialog(key, kind, backdrop, panel)
		fn(backdrop, panel)
	})
}

type dialogMotion struct {
	enter *ui.Animated
	exit  *ui.Transition
}

func (a *app) animateDialog(key string, kind dialogKind, backdrop, panel ui.Element) {
	c := ui.Current()
	in, out := 230*time.Millisecond, 145*time.Millisecond
	shrink, travel, fade := float32(.045), float32(10), float32(1.45)
	exitScale, exitY := float32(.97), float32(6)
	if kind == paletteDialog {
		in, out = 190*time.Millisecond, 120*time.Millisecond
		shrink, travel, fade = .025, 6, 1.55
		exitScale, exitY = .98, 4
		panel.Style(s.Origin(.5, .25))
	}
	m := a.dialogTransition(key, in, out)
	if m == nil {
		backdrop.Material(dialogScrim(kind, 1))
		return
	}
	// Override DialogBase's automatic backdrop entrance fade: the
	// material animates its own strength, separately from the panel.
	backdrop.Style(s.Enter(s.Opacity(1)), s.Exit(s.Opacity(0)), ui.Animate(m.exit)).
		MaterialFunc(func() ui.Material { return dialogScrim(kind, m.enter.Get()) })
	panel.Style(s.Exit(s.Opacity(0), s.Scale(exitScale), s.Y(exitY)), ui.Animate(m.exit),
		s.Dynamic(func() s.Attr {
			v := min(max(m.enter.Get(), 0), 1)
			if v == 1 {
				return s.Attr{}
			}
			if c.Preferences().ReduceMotion {
				return s.Opacity(v)
			}
			return s.Of(s.Opacity(min(1, fade*v)), s.Scale(1-shrink*(1-v)), s.Y(px(c.Theme(), travel)*(1-v)))
		}))
}

// dialogTransition runs the spring shared by dialogs and drawers. Returns
// nil for instant changes, e.g. snapshots or the app's Reduce motion.
func (a *app) dialogTransition(key string, in, out time.Duration) *dialogMotion {
	c := ui.Current()
	// A Dynamic builds its replacement before disposing the old tree.
	// Carry the spring over on a revision (e.g. a settings section change)
	// and suppress the old layer's exit: it would double the scrim.
	previous := a.dialogs[key]
	if previous != nil {
		previous.exit.ExitDuration = -1
	}
	if c.Instant() || a.prefs.Appearance.ReduceMotion {
		return nil
	}
	anim := ui.Animation{Spring: ui.SpringOptions{Duration: in, Precision: .002}}
	start := float32(.15) // visible even on the first, unticked frame
	if previous != nil {
		start = previous.enter.Peek()
		anim.Spring.Velocity = previous.enter.Velocity()
	}
	if ui.Untrack(c.Preferences).ReduceMotion {
		anim = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}
	}
	enter := ui.NewAnimated(start, anim)
	enter.Set(1)
	// Only Exit animates opacity and pose here. The entrance is driven
	// directly by enter; MyGo suppresses exit poses under Reduce Motion.
	exit := &ui.Transition{Colors: true, ExitDuration: out, ExitEase: ui.EaseOut}
	motion := &dialogMotion{enter, exit}
	if a.dialogs == nil {
		a.dialogs = make(map[string]*dialogMotion)
	}
	a.dialogs[key] = motion
	ui.OnCleanup(func() {
		if a.dialogs[key] == motion {
			delete(a.dialogs, key)
		}
	})
	return motion
}
