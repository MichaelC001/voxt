package main

// The live parts of the main window: a session's levels, live text and
// draft, the time a try shows, and the relative times of the history.
// They change many times a second (a session) or every minute: what shows
// them reads liveRev or minuteRev in a Dynamic of its own or a binding,
// and the window, made anew on a.rev, is not (MyGo 1.0 makes a Dynamic's
// elements anew: an open menu closed, a composing input method lost its
// word, a hover went, every 250 ms in a try).

import (
	"reflect"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/session"
)

// bumpLive tells what shows a session's live parts.
func (a *app) bumpLive() {
	if a != nil && !a.winAway && a.liveRev != nil {
		a.liveRev.Set(a.liveRev.Peek() + 1)
	}
}

// bumpMinute tells what shows relative times.
func (a *app) bumpMinute() {
	if a != nil && !a.winAway && a.minuteRev != nil {
		a.minuteRev.Set(a.minuteRev.Peek() + 1)
	}
}

// liveOnly reports whether s differs from was only in its live parts:
// its levels, when it was first heard, its live text and its draft.
func liveOnly(was, s session.Snapshot) bool {
	strip := func(x session.Snapshot) session.Snapshot {
		x.Rev, x.Levels, x.HeardAt, x.Partial, x.Draft = 0, nil, time.Time{}, "", ""
		return x
	}
	return reflect.DeepEqual(strip(was), strip(s))
}

// tickWhile re-runs after d while on reports true, bumping liveRev: the
// time a try shows. Call it in a Dynamic reading liveRev; the timer goes
// with the Dynamic's run.
func (a *app) tickWhile(d time.Duration, on bool) {
	if !on {
		return
	}
	cancel := ui.Current().After(d, a.bumpLive)
	ui.OnCleanup(cancel)
}

// minuteTicks bumps minuteRev every minute while the window shows
// (view).
func (a *app) minuteTicks() {
	c := ui.Current()
	var arm func()
	arm = func() {
		c.After(time.Minute, func() {
			a.bumpMinute()
			arm()
		})
	}
	arm()
}

// peekModelStatus is the models' statuses now, as readModelStatus would
// take them (memory only).
func (a *app) peekModelStatus() map[string]models.Status {
	next := map[string]models.Status{}
	for _, m := range models.Catalog() {
		next[m.ID] = a.models.Status(m.ID)
	}
	return next
}

// progressOnly reports whether the statuses differ only in downloads'
// bytes (Done): a download's progress.
func progressOnly(was, now map[string]models.Status) bool {
	if was == nil || len(was) != len(now) {
		return false
	}
	for id, n := range now {
		w, ok := was[id]
		if !ok || !w.Downloading || !n.Downloading {
			if !ok || !reflect.DeepEqual(w, n) {
				return false
			}
			continue
		}
		w.Done, n.Done = 0, 0
		if !reflect.DeepEqual(w, n) {
			return false
		}
	}
	return true
}

// modelStatusOf is model id's status as last read, else st (the one the
// view was made with).
func (a *app) modelStatusOf(id string, st models.Status) models.Status {
	if s, ok := a.modelStatus[id]; ok {
		return s
	}
	return st
}

// downloadFraction is model id's download progress (0–1), a binding that
// follows liveRev.
func (a *app) downloadFraction(id string, st models.Status) func() float64 {
	return func() float64 {
		_ = a.liveRev.Get()
		s := a.modelStatusOf(id, st)
		if s.Total <= 0 {
			return 0
		}
		return float64(s.Done) / float64(s.Total)
	}
}
