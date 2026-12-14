package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/llmrt"
	"github.com/hehehai/VoxtMini/internal/llmrt/llmrttest"
	"github.com/hehehai/VoxtMini/internal/macx"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/omni/omnitest"
	"github.com/hehehai/VoxtMini/internal/resident"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

var (
	calm     = macx.SystemMemory{Pressure: "normal", SwapUsedBytes: 7 << 30, SwapTotalBytes: 10 << 30}
	warned   = macx.SystemMemory{Pressure: "warning"}
	swapping = macx.SystemMemory{Pressure: "normal", SwapUsedBytes: 95, SwapTotalBytes: 100}
)

// TestPressureUnloads: only Automatic, no session, short of memory
// (macOS's pressure warning or critical; a full swap alone is not), and
// only the models idle for a minute.
func TestPressureUnloads(t *testing.T) {
	now := time.Unix(1000, 0)
	marks := map[string]time.Time{
		"asr.fast":   now.Add(-pressureIdle),
		"llm.fast":   now.Add(-pressureIdle + time.Second),
		"vad.silero": now.Add(-time.Hour),
	}
	auto := settings.Models{KeepLoaded: settings.KeepAuto}
	idle := []string{"asr.fast", "vad.silero"}
	for _, c := range []struct {
		name string
		keep settings.Models
		live bool
		mem  macx.SystemMemory
		want []string
	}{
		{"calm", auto, false, calm, nil},
		{"warning", auto, false, warned, idle},
		{"critical", auto, false, macx.SystemMemory{Pressure: "critical"}, idle},
		{"swap 95%, pressure normal", auto, false, swapping, nil},
		{"swap 95%, no level", auto, false, macx.SystemMemory{SwapUsedBytes: 95, SwapTotalBytes: 100}, nil},
		{"no swap", auto, false, macx.SystemMemory{Pressure: "normal"}, nil},
		{"a session runs", auto, true, warned, nil},
		{"15 minutes", settings.Models{KeepLoaded: settings.Keep15Min}, false, warned, nil},
		{"until quit", settings.Models{KeepLoaded: settings.KeepUntilQuit}, false, warned, nil},
	} {
		if got := pressureUnloads(marks, now, c.keep, c.live, c.mem); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestPressureUnloadsIdleModels: the models idle for a minute go when
// macOS reports memory pressure, stay when it does not (a full swap
// alone included) or after less than a minute.
func TestPressureUnloadsIdleModels(t *testing.T) {
	fakeOmni(t, omnitest.Opts{})
	a, _, _ := newTestApp(t)
	t.Setenv(llmrt.DevEnv, "")
	var mem atomic.Value
	mem.Store(calm)
	var reads atomic.Int32
	b := &a.pressure
	b.read = func() (macx.SystemMemory, error) {
		if reads.Add(1) == 3 {
			// The first warning races a change away from Automatic
			// and back. Its callback must not unload for the new timer.
			a.pressureKeep(settings.Models{KeepLoaded: settings.KeepUntilQuit})
			a.pressureKeep(settings.Models{KeepLoaded: settings.KeepAuto})
		}
		return mem.Load().(macx.SystemMemory), nil
	}
	check := func(now time.Time) {
		b.mu.Lock()
		seq := b.seq
		b.mu.Unlock()
		a.pressureTick(seq, now)
	}
	seedModels(t, a, models.ASRFast, models.VADSilero, models.LLMFast)
	self, _ := os.Executable()
	a.llmrt = llmrt.New(llmrt.Config{Bin: self, Env: append(llmrttest.Env(""), omnitest.EnvFake+"="), IdleTimeout: -1,
		OnModel: a.modelEvents(workerLLM), BeforeLoad: a.beforeLoad()})
	if _, _, err := a.local.ASR(context.Background(), models.ASRFast); err != nil {
		t.Fatal(err)
	}
	chat, _, err := a.local.LLM(context.Background(), models.LLMFast)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chat.Chat(context.Background(), llm.Request{Messages: []llm.Message{{Role: llm.User, Content: "hi"}}}); err != nil {
		t.Fatal(err)
	}
	idle := func(id string) bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		_, ok := b.idle[id]
		return ok
	}
	for _, id := range []string{models.ASRFast, models.VADSilero, models.LLMFast} {
		eventually(t, id+" idle", func() bool { return idle(id) })
	}
	later := time.Now().Add(pressureIdle + time.Second)
	check(later) // calm: all stay
	if st := a.llmrt.Status(); st.State != llmrt.Ready {
		t.Fatalf("calm: %+v", st)
	}
	mem.Store(swapping)
	check(later.Add(pressurePoll)) // swap 95 %, pressure normal: all stay
	if st := a.llmrt.Status(); st.State != llmrt.Ready {
		t.Fatalf("swap only: %+v", st)
	}
	mem.Store(warned)
	check(time.Now())
	if st := a.llmrt.Status(); st.State != llmrt.Ready {
		t.Fatalf("idle for less than a minute: %+v", st)
	}
	// A fixed choice keeps them, and reads nothing.
	a.updateSettings(func(s *settings.Settings) { s.Models.KeepLoaded = settings.Keep15Min })
	check(later.Add(2 * pressurePoll))
	if reads.Load() != 2 || a.llmrt.Status().State != llmrt.Ready {
		t.Errorf("%d reads, want only calm and swap alone; %+v", reads.Load(), a.llmrt.Status())
	}
	a.updateSettings(func(s *settings.Settings) { s.Models.KeepLoaded = settings.KeepAuto })
	check(later.Add(2 * pressurePoll))
	if reads.Load() != 3 || a.llmrt.Status().State != llmrt.Ready || len(a.omniRT.Processes()) != 2 {
		t.Fatal("an obsolete pressure read unloaded a model")
	}
	check(later.Add(3 * pressurePoll))
	eventually(t, "the unloads", func() bool {
		return a.llmrt.Status().State == llmrt.Stopped && len(a.omniRT.Processes()) == 0
	})
	eventually(t, "checks stopped", func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		return len(b.idle) == 0 && b.timer == nil
	})
}

// TestPressureTimer advances the real AfterFunc on a fake clock. The
// first wake follows the oldest idle model, not the first load.
func TestPressureTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &app{}
		b := &a.pressure
		reads := 0
		b.read = func() (macx.SystemMemory, error) {
			reads++
			return macx.SystemMemory{}, errors.New("not a Mac")
		}
		note := func(kind resident.Kind, id string) {
			a.noteModel(resident.Event{Kind: kind, ID: id}, time.Now())
		}
		advance := func(d time.Duration, want int, armed bool) {
			t.Helper()
			time.Sleep(d)
			synctest.Wait()
			if reads != want || (b.timer != nil) != armed {
				t.Fatalf("after %v: reads %d, armed %t; want %d, %t", d, reads, b.timer != nil, want, armed)
			}
		}
		note(resident.Loaded, "speech")
		advance(time.Hour, 0, false)
		note(resident.Idle, "speech")
		first := b.seq
		advance(pressurePoll, 0, true)
		note(resident.Idle, "language")
		if b.seq != first || time.Until(b.due) != pressureIdle-pressurePoll {
			t.Fatal("second idle model moved the first check")
		}
		note(resident.Busy, "speech")
		advance(pressureIdle-time.Nanosecond, 0, true)
		advance(time.Nanosecond, 1, true)
		advance(pressurePoll, 2, true) // even a read error rearms
		note(resident.Unloaded, "language")
		advance(time.Hour, 2, false) // only busy speech remains

		a.applyKeepLoaded(settings.Models{KeepLoaded: settings.KeepUntilQuit})
		note(resident.Idle, "speech")
		advance(time.Hour, 2, false)
		a.applyKeepLoaded(settings.Models{KeepLoaded: settings.KeepAuto})
		advance(0, 3, true) // already eligible
		old := b.seq
		a.applyKeepLoaded(settings.Models{KeepLoaded: settings.Keep15Min})
		advance(time.Hour, 3, false)
		a.applyKeepLoaded(settings.Models{KeepLoaded: settings.KeepAuto})
		a.pressureTick(old, time.Now()) // a stopped callback, racing the new check
		advance(0, 4, true)
		note(resident.Busy, "speech")
		advance(time.Hour, 4, false)
	})
}

// Even a model long idle may be needed later in the current session.
// A check skips the syscall but must resume without a new model event.
func TestPressureDuringSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &app{}
		reads := 0
		a.pressure.read = func() (macx.SystemMemory, error) { reads++; return calm, nil }
		a.mgr = session.New(session.Config{Resolve: func(ctx context.Context, _ session.ModelNeeds, _ settings.Settings) (session.Services, error) {
			<-ctx.Done()
			return session.Services{}, ctx.Err()
		}})
		id, err := a.mgr.Start(session.StartRequest{Kind: store.KindRewrite, Text: &session.TextInput{Raw: "hello"}})
		if err != nil {
			t.Fatal(err)
		}
		a.noteModel(resident.Event{Kind: resident.Idle, ID: "speech"}, time.Now())
		time.Sleep(pressureIdle + 3*pressurePoll)
		synctest.Wait()
		if reads != 0 || !a.sessionLive() {
			t.Errorf("live session: %d memory reads", reads)
		}
		a.mgr.Cancel(id)
		synctest.Wait()
		time.Sleep(pressurePoll)
		synctest.Wait()
		if reads != 1 {
			t.Errorf("session ended: %d reads, want 1", reads)
		}
		a.noteModel(resident.Event{Kind: resident.Unloaded, ID: "speech"}, time.Now())
	})
}
