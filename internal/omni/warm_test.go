package omni

import (
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hehehai/VoxtMini/internal/resident"
)

func TestWarmReady(t *testing.T) {
	for _, id := range []string{ASRFast, VADSilero} {
		t.Run(id, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var events []resident.Kind
				s := readyForWarm(id, func(ev resident.Event) { events = append(events, ev.Kind) })
				p, timer := s.proc, s.idle
				// The synthetic server exits when it receives shutdown.
				r, w := io.Pipe()
				p.stdin = w
				go func() {
					_, _ = io.Copy(io.Discard, r)
					close(p.exited)
				}()

				time.Sleep(45 * time.Second)
				s.rt.Warm(s.spec, s.dir)
				synctest.Wait()
				if !slices.Equal(events, []resident.Kind{resident.Loaded, resident.Idle, resident.Busy, resident.Idle}) {
					t.Fatalf("warm events: %v", events)
				}
				if s.idle != timer || s.leases != 0 {
					t.Fatal("warm replaced the idle timer or kept a lease")
				}
				time.Sleep(time.Minute - time.Nanosecond)
				if !s.running() {
					t.Fatal("warm did not refresh the idle deadline")
				}
				time.Sleep(time.Nanosecond)
				synctest.Wait()
				if p.alive() {
					t.Fatal("server did not stop at the refreshed deadline")
				}
			})
		})
	}
}

func TestWarmReadyMiss(t *testing.T) {
	for name, prepare := range map[string]func(*server){
		"different directory": func(s *server) { s.dir += "/new" },
		"closed":              func(s *server) { s.rt.closed = true },
		"switch":              func(s *server) { s.rt.draining = []*server{s} },
		"retired":             func(s *server) { s.retired = true },
		"starting":            func(s *server) { s.start = &startOp{} },
		"busy":                func(s *server) { s.leases++ },
		"stopping":            func(s *server) { s.proc.halting.Store(true) },
		"exited":              func(s *server) { close(s.proc.exited) },
		"unloaded":            func(s *server) { s.proc = nil },
	} {
		t.Run(name, func(t *testing.T) {
			s := readyForWarm(ASRFast, nil)
			defer s.idle.Stop()
			prepare(s)
			if s.rt.warmReady(s.spec, s.dir) {
				t.Fatal("warm bypassed normal acquisition")
			}
		})
	}
}
