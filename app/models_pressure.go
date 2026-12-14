package main

// Memory-aware unloading (audit #37, WP-A): with "Keep models loaded" on
// Automatic, a model left idle for a minute is unloaded when the Mac is
// short of memory (macOS's memory pressure is warning or critical),
// instead of waiting out its 5 or 10 minutes: under pressure an idle
// model is compressed or swapped out anyway (so keeping it does not make
// the next dictation quicker) and its gigabytes push the user's other
// apps into swap. The swap's use alone does not count (user,
// 2026-11-14): on a Mac whose swap stays nearly full it would unload
// after every dictation. A fixed choice keeps its time; a session that runs is
// never interrupted.
//
// The pressure is read with sysctl (macx.ReadSystemMemory, microseconds)
// every pressurePoll once an idle model can be unloaded. When each
// model last went idle comes from the runtimes' resident events
// (modelEvents, family_runtime.go). Goroutine-safe: the events and the
// checks run on goroutines of their own.

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hehehai/VoxtMini/internal/macx"
	"github.com/hehehai/VoxtMini/internal/resident"
	"github.com/hehehai/VoxtMini/internal/settings"
)

const (
	// pressurePoll is how often the memory is read while a model is eligible.
	pressurePoll = 30 * time.Second
	// pressureIdle is how long a model must be idle to go under pressure.
	pressureIdle = time.Minute
)

// pressureBook tracks idle models even on a fixed setting: switching
// back to Automatic must not forget how long they have been idle.
type pressureBook struct {
	mu             sync.Mutex
	fixed          bool
	idle           map[string]time.Time
	timer          *time.Timer
	due, pollAfter time.Time
	seq            uint64                            // rejects a stopped timer whose callback already started
	read           func() (macx.SystemMemory, error) // tests; nil: macx.ReadSystemMemory
}

// pressureKeep runs on startup and on a saved change, not on every
// resident event (reading the settings makes a deep copy).
func (a *app) pressureKeep(m settings.Models) {
	b := &a.pressure
	b.mu.Lock()
	defer b.mu.Unlock()
	_, auto := m.KeepFor()
	b.fixed = !auto
	a.schedulePressure()
}

func (a *app) noteModel(ev resident.Event, now time.Time) {
	b := &a.pressure
	b.mu.Lock()
	defer b.mu.Unlock()
	if ev.Kind == resident.Idle {
		if b.idle == nil {
			b.idle = make(map[string]time.Time)
		}
		b.idle[ev.ID] = now
	} else { // Loaded (busy until Idle), Busy or Unloaded
		delete(b.idle, ev.ID)
	}
	a.schedulePressure()
}

// schedulePressure (mu held) sleeps until the oldest idle model qualifies,
// then checks every pressurePoll. Recompute on events and setting changes.
func (a *app) schedulePressure() {
	b := &a.pressure
	var due time.Time
	if !b.fixed {
		for _, since := range b.idle {
			if d := since.Add(pressureIdle); due.IsZero() || d.Before(due) {
				due = d
			}
		}
		if !due.IsZero() && due.Before(b.pollAfter) {
			due = b.pollAfter
		}
	}
	if due.Equal(b.due) {
		return
	}
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.due = due
	b.seq++
	if !due.IsZero() {
		seq := b.seq
		b.timer = time.AfterFunc(time.Until(due), func() { a.pressureTick(seq, time.Now()) })
	}
}

// shortOfMemory reports whether m says the Mac is short of memory:
// macOS's pressure level only, whatever the swap's use.
func shortOfMemory(m macx.SystemMemory) bool {
	return m.Pressure == "warning" || m.Pressure == "critical"
}

// pressureUnloads are the models to unload now: with keep Automatic, no
// session running and the Mac short of memory, those idle for
// pressureIdle, in id order.
func pressureUnloads(idle map[string]time.Time, now time.Time, keep settings.Models, live bool, m macx.SystemMemory) []string {
	if _, auto := keep.KeepFor(); !auto || live || !shortOfMemory(m) {
		return nil
	}
	var out []string
	for id, since := range idle {
		if now.Sub(since) >= pressureIdle {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// Reserve the next poll before doing any work. Unloads can send events
// immediately; another idle model must not trigger a second check. A
// session skips this read but may need a check after it ends.
func (a *app) pressureTick(seq uint64, now time.Time) {
	b := &a.pressure
	b.mu.Lock()
	if seq != b.seq || b.timer == nil || now.Before(b.due) {
		b.mu.Unlock()
		return
	}
	b.pollAfter = now.Add(pressurePoll)
	a.schedulePressure()
	seq = b.seq
	b.mu.Unlock()
	if a.sessionLive() {
		return
	}
	if _, auto := a.keepSetting().KeepFor(); !auto {
		return
	}
	read := b.read
	if read == nil {
		read = macx.ReadSystemMemory
	}
	m, err := read()
	if err != nil || !shortOfMemory(m) {
		return
	}
	keep, live := a.keepSetting(), a.sessionLive()
	b.mu.Lock()
	ids := pressureUnloads(b.idle, now, keep, live, m)
	b.mu.Unlock()
	var what []string
	for _, id := range ids {
		// The check or a previous unload may have raced a new use.
		b.mu.Lock()
		since, ok := b.idle[id]
		idle := seq == b.seq && ok && now.Sub(since) >= pressureIdle
		b.mu.Unlock()
		if !idle || a.sessionLive() {
			continue
		}
		what = append(what, fmt.Sprintf("%s (idle %s)", id, now.Sub(since).Round(time.Second)))
		a.unloadIdleModel(id) // family_runtime.go: never one in use
	}
	if len(what) > 0 {
		log.Printf("models: %s: unloading the idle %s", m, strings.Join(what, ", "))
	}
}

// sessionLive reports whether a session runs (goroutine-safe): its
// models stay, idle or not (a language model waits while the user
// speaks).
func (a *app) sessionLive() bool {
	return a.mgr != nil && a.mgr.Current().State.Live()
}
