package omni

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/resident"
)

// A ready idle server, without launching a process.
func readyForWarm(id string, onModel func(resident.Event)) *server {
	rt := NewRuntime(Config{OnModel: onModel, IdleTimeout: time.Minute})
	spec, _ := Lookup(id)
	s := newServer(rt, spec, "/models/"+id)
	rt.servers[id+"\x00"+s.dir] = s
	p := &process{cmd: &exec.Cmd{Process: &os.Process{Pid: 42}}, exited: make(chan struct{})}
	s.proc, s.loaded = p, p
	s.report()
	s.armIdle(p)
	return s
}

// Measure each completed Warm (through the idle event), not just the
// cost of queueing it. No family file I/O in this benchmark.
func BenchmarkWarmReady(b *testing.B) {
	for _, id := range []string{ASRFast, VADSilero} {
		b.Run(id, func(b *testing.B) {
			idle := make(chan struct{}, 1)
			s := readyForWarm(id, func(ev resident.Event) {
				if ev.Kind == resident.Idle {
					idle <- struct{}{}
				}
			})
			<-idle
			b.ReportAllocs()
			for b.Loop() {
				s.rt.Warm(s.spec, s.dir)
				<-idle
			}
			s.mu.Lock()
			s.idle.Stop()
			s.mu.Unlock()
		})
	}
}
