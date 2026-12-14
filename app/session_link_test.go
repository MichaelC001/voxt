package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/permission"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/store"
)

func TestSessionRedraws(t *testing.T) {
	a := &app{liveRev: ui.NewSignal[uint64](0), rev: ui.NewSignal[uint64](0), ovRev: ui.NewSignal[uint64](0)}
	a.connectEvents()
	a.perms.mic = permission.NotDetermined
	var queue []func()
	a.postQueue = func(fn func()) { queue = append(queue, fn) }
	var seen uint64
	a.onSession = append(a.onSession, func(was, s session.Snapshot) {
		seen++
		if was.Rev != seen-1 || s.Rev != seen {
			t.Fatalf("session observer got %d → %d at update %d", was.Rev, s.Rev, seen)
		}
	})

	s := session.Snapshot{ID: "normal", State: session.Recording, Kind: store.KindRewrite}
	post := func() {
		s.Rev++
		a.postSession(s)
	}
	flush := func(main, overlay uint64) {
		t.Helper()
		before, beforeOverlay := a.rev.Peek(), a.ovRev.Peek()
		for _, fn := range queue {
			fn()
		}
		queue = nil
		if got, ov := a.rev.Peek()-before, a.ovRev.Peek()-beforeOverlay; got != main || ov != overlay {
			t.Errorf("rev %d: main and overlay bumps = %d, %d; want %d, %d", s.Rev, got, ov, main, overlay)
		}
		if seen != s.Rev {
			t.Fatalf("observer saw %d snapshots, want %d", seen, s.Rev)
		}
	}

	post()
	if seen != 0 {
		t.Fatal("snapshot applied before queued work ran")
	}
	flush(1, 1)
	s.HeardAt = time.Unix(1, 0)
	post()
	flush(1, 1) // first audio grants microphone permission
	if a.perms.mic != permission.Granted {
		t.Fatal("microphone permission unchanged")
	}
	for i := range 100 {
		s.Levels = []float64{float64(i) / 100}
		s.Partial += "a"
		post()
	}
	flush(0, 100)
	s.State = session.Composing
	post()
	flush(1, 1)
	for range 100 {
		s.Draft += "b"
		post()
	}
	flush(0, 100)
	s.State = session.Cancelled
	post()
	flush(1, 0)

	s = session.Snapshot{Rev: s.Rev, ID: "try", Try: true, State: session.Recording, Kind: store.KindRewrite}
	post()
	s.Partial = "preview"
	post()
	s.State = session.Composing
	post()
	s.Draft = "draft"
	post()
	flush(2, 0) // only the two state changes rebuild the page
	if n := a.liveRev.Peek(); n != 4 {
		t.Errorf("Try received %d live updates, want all four", n)
	}
	a.postSession(session.Snapshot{Rev: s.Rev - 1, State: session.Recording})
	flush(0, 0)
}
