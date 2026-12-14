package main

// The memory the loaded models use, on the Local models page: the speech
// models' servers (internal/omni) and the language models' process
// (internal/llmrt) are processes of their own, measured by their process
// ids (macx.Memory: the footprint, or the resident memory when the
// weights are mapped from their file) off the main thread, when the page
// shows and every few seconds while it stays in front. Views read
// a.modelMem only.

import (
	"maps"
	"sync/atomic"
	"time"

	"github.com/hehehai/VoxtMini/internal/llmrt"
	"github.com/hehehai/VoxtMini/internal/macx"
	"github.com/hehehai/VoxtMini/internal/resident"
)

// memPoll is how often the page measures the loaded models again.
const memPoll = 3 * time.Second

// memoryState is what the Local models page knows of the loaded models.
type memoryState struct {
	// modelMem is each loaded model's memory in bytes (0: loaded, not
	// measured); a model that is not loaded is absent.
	modelMem map[string]int64
	// memWatch is non-nil only while the page shows. A new visit
	// invalidates the old timer, measurements and queued results.
	memWatch atomic.Pointer[memoryWatch]
	pressure pressureBook // models_pressure.go: goroutine-safe
}

// procMemory measures the process with pid (a test seam).
var procMemory = func(pid int) (int64, error) {
	m, err := macx.Memory(pid)
	return m.InUse(), err
}

// loadedProc is a loaded model's process.
type loadedProc struct {
	id  string
	pid int
	// reported is the memory the process last reported itself (the
	// language models' process does, after a load or a chat), for when
	// it cannot be measured.
	reported int64
}

// loadedModels lists the models loaded now and their processes (memory
// only; goroutine-safe). The speech models' list has Silero's server
// too, which no card shows.
func (a *app) loadedModels() []loadedProc {
	var out []loadedProc
	a.omniMu.Lock()
	ort := a.omniRT
	a.omniMu.Unlock()
	if ort != nil {
		for _, p := range ort.Processes() {
			out = append(out, loadedProc{id: p.ID, pid: p.PID})
		}
	}
	if lrt := a.llmMade(); lrt != nil {
		// Status, not Memory(ctx): asking the process would start its
		// idle time again, and a page left open would keep the model
		// loaded.
		st := lrt.Status()
		// Held changes with the resident event, just before Status gets
		// the new model's report. Never use the previous model's bytes.
		if id := lrt.Held(); st.State == llmrt.Ready && id != "" {
			p := loadedProc{id: id, pid: st.PID}
			if st.Model != nil && st.Model.ID == id {
				p.reported = max(st.Memory.FootprintBytes, st.Memory.ResidentBytes)
			}
			out = append(out, p)
		}
	}
	return out
}

// A watch has one chain of measurements. A change of residents
// invalidates a measurement in progress, even if already queued.
type memoryWatch struct {
	revision atomic.Uint64
}

func (a *app) modelsShown() {
	if !a.onScreen() || a.memWatch.Load() != nil {
		return
	}
	w := new(memoryWatch)
	a.memWatch.Store(w)
	a.readModelMemory(w, 0, resident.Event{})
}

// modelMemoryEvent runs on a runtime's event goroutine. Only a change
// of membership matters: idle/busy transitions never start another read.
func (a *app) modelMemoryEvent(ev resident.Event) {
	if w := a.memWatch.Load(); w != nil && (ev.Kind == resident.Loaded || ev.Kind == resident.Unloaded) {
		rev := w.revision.Add(1)
		a.dispatch(func() {
			if a.memWatch.Load() == w && w.revision.Load() == rev && a.onScreen() {
				a.readModelMemory(w, rev, ev)
			}
		})
	}
}

// readModelMemory starts a poll chain. Keep the timer off the UI queue:
// a.later would redraw even for an unchanged sample. The previous map
// is immutable; views get a new one only if a value changed.
func (a *app) readModelMemory(w *memoryWatch, rev uint64, ev resident.Event) {
	prev := a.modelMem
	current := func() bool { return a.memWatch.Load() == w && w.revision.Load() == rev }
	var poll func()
	poll = func() {
		if !current() {
			return
		}
		ps := a.loadedModels()
		mem := make(map[string]int64, len(ps))
		for _, p := range ps {
			// A resident change needs only the new process's size. The
			// family has just measured it, and the others can wait.
			if ev.Kind == resident.Loaded && ev.ID == p.id && ev.PID == p.pid {
				mem[p.id] = ev.Bytes
			} else if b, ok := prev[p.id]; ev.Kind != "" && ok {
				mem[p.id] = b
			} else {
				mem[p.id] = processBytes(p.pid, p.reported)
			}
		}
		ev = resident.Event{}
		if !current() {
			return
		}
		if !maps.Equal(prev, mem) {
			prev = mem
			a.dispatch(func() {
				if !current() || !a.onScreen() {
					return
				}
				old := a.modelMem
				a.modelMem = mem
				// Only sizes moved: the cards' marks follow liveRev.
				if maps.EqualFunc(old, mem, func(_, _ int64) bool { return true }) {
					a.bumpLive()
				} else {
					a.bump()
				}
			})
		}
		if len(mem) > 0 {
			if a.laterHook != nil {
				a.laterHook(memPoll, poll)
			} else if a.win != nil {
				time.AfterFunc(memPoll, poll)
			}
		}
	}
	a.async(poll)
}

// processBytes is the process measurement, falling back to its own report.
func processBytes(pid int, reported int64) int64 {
	if pid > 0 {
		if b, err := procMemory(pid); err == nil && b > 0 {
			return b
		}
	}
	return reported
}

// onScreen is whether the main window shows; tests without a window or
// its fake (winShown) count as shown.
func (a *app) onScreen() bool {
	if a.win == nil && a.winShown == nil {
		return true
	}
	return a.windowShown() // dock.go
}
