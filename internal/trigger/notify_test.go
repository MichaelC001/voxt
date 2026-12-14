package trigger

import (
	"testing"

	"github.com/hehehai/VoxtMini/internal/session"
)

func BenchmarkNotifyWithoutWaiters(b *testing.B) {
	s := New(Config{})
	for b.Loop() {
		s.Notify(session.Snapshot{})
	}
}

func TestNotifyWakesAllWaitersOnce(t *testing.T) {
	s := New(Config{})
	for range 3 {
		first, second := s.waitSignal(), s.waitSignal()
		select {
		case <-first:
			t.Fatal("stale notification")
		default:
		}
		s.Notify(session.Snapshot{})
		for _, ch := range []<-chan struct{}{first, second} {
			select {
			case <-ch:
			default:
				t.Fatal("waiter missed notification")
			}
		}
		s.Notify(session.Snapshot{}) // No waiters
	}
}
