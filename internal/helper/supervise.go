package helper

import (
	"context"
	"encoding/json"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/procio"
)

// LogSource is the source of the helper's lines in the logs.
const LogSource = "helper"

// New returns a Supervisor for cfg. Nothing runs until Start.
func New(cfg Config) Supervisor {
	if cfg.HelloTimeout == 0 {
		cfg.HelloTimeout = 10 * time.Second
	}
	if cfg.MaxRestarts == 0 {
		cfg.MaxRestarts = 3
	}
	if cfg.RestartWindow == 0 {
		cfg.RestartWindow = 10 * time.Minute
	}
	if cfg.CancelGrace == 0 {
		cfg.CancelGrace = 3 * time.Second
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	if cfg.SlowCall == 0 {
		cfg.SlowCall = 500 * time.Millisecond
	}
	return &supervisor{cfg: cfg, status: Status{State: Stopped, Since: time.Now()}}
}

type supervisor struct {
	cfg    Config
	ctrlID atomic.Int64

	mu       sync.Mutex // guards the fields below
	status   Status
	proc     *proc         // the running process; nil when none
	ready    chan struct{} // closed when the current start succeeded or failed
	restarts []time.Time   // automatic restarts within the window
	timer    *time.Timer   // the pending automatic restart
	stopped  bool
}

// proc is one helper process.
type proc struct {
	s *supervisor
	procio.Process
	exited chan struct{}

	mu      sync.Mutex
	pending map[string]*call // nil after exit

	pcmCalls atomic.Int32 // calls accepting typed frames; a hint, not used for routing
	// Set before the process is killed for a reason of the supervisor.
	failReason FailReason
	failErr    string
	noRestart  bool
}

type call struct {
	method   string
	notify   func(proto.Message)
	pcm      func(*proto.PCMParams)
	done     chan struct{}
	result   json.RawMessage
	err      error
	answered time.Time // when the reader read the response line
}

func (s *supervisor) Start(ctx context.Context) error {
	s.mu.Lock()
	s.stopped = false
	idle := s.proc == nil && s.timer == nil
	s.mu.Unlock()
	if idle {
		s.spawn(false)
	}
	return nil
}

func (s *supervisor) publish(st Status) { s.cfg.Bus.Publish(StatusChanged{Status: st}) }

// statusLocked is a copy of the status to publish. Caller holds s.mu.
func (s *supervisor) statusLocked() Status {
	st := s.status
	if st.Hello != nil {
		h := *st.Hello
		h.Methods = slices.Clone(h.Methods)
		st.Hello = &h
	}
	if s.proc != nil {
		st.Running = s.proc.running()
	}
	return st
}

func (s *supervisor) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

func (s *supervisor) Call(ctx context.Context, id, method string, params any, notify func(proto.Message)) (json.RawMessage, error) {
	return s.invoke(ctx, id, method, params, &call{notify: notify})
}

// CallCapture is Call with a second callback for frames we can decode
// directly. Other notifications (including noncanonical PCM) go to notify.
func (s *supervisor) CallCapture(ctx context.Context, id string, params proto.CaptureParams, notify func(proto.Message), pcm func(*proto.PCMParams)) (json.RawMessage, error) {
	return s.invoke(ctx, id, proto.MethodCaptureStart, params, &call{notify: notify, pcm: pcm})
}

func (s *supervisor) invoke(ctx context.Context, id, method string, params any, c *call) (json.RawMessage, error) {
	tr := Trace{ID: id, Method: method, Start: time.Now()}
	p, err := s.readyProc(ctx)
	tr.Ready = time.Since(tr.Start)
	var raw json.RawMessage
	if err == nil {
		raw, err = p.call(ctx, id, method, params, c, &tr)
	}
	tr.Returned = time.Since(tr.Start)
	if err != nil {
		tr.Err = err.Error()
	}
	s.traced(tr)
	return raw, err
}

// traced hands a finished call's trace to Config.OnTrace, and logs a
// control request slower than Config.SlowCall with its phases.
func (s *supervisor) traced(tr Trace) {
	if s.cfg.OnTrace != nil {
		s.cfg.OnTrace(tr)
	}
	if tr.Returned >= s.cfg.SlowCall && !proto.IsJob(tr.Method) {
		s.emit(core.LogEntry{Time: time.Now(), Level: core.SeverityWarning, Source: LogSource, Message: "slow call: " + tr.String()})
	}
}

func (s *supervisor) Restart() error {
	s.mu.Lock()
	s.stopped = false
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.restarts = nil
	s.status.Restarts = 0
	p := s.proc
	s.proc = nil
	// Callers wait for the new process instead of failing.
	s.status.State, s.status.Since = Starting, time.Now()
	if s.ready == nil || isClosed(s.ready) {
		s.ready = make(chan struct{})
	}
	s.mu.Unlock()
	if p != nil {
		p.Kill()
		<-p.exited
	}
	s.spawn(false)
	return nil
}

func (s *supervisor) Stop() {
	s.mu.Lock()
	s.stopped = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	p := s.proc
	s.proc = nil
	s.status.State, s.status.PID, s.status.Hello = Stopped, 0, nil
	s.status.RestartAt, s.status.Since = time.Time{}, time.Now()
	if s.ready != nil && !isClosed(s.ready) {
		close(s.ready)
	}
	st := s.statusLocked()
	s.mu.Unlock()
	if p != nil {
		p.Shutdown(p.exited, func(ctx context.Context) {
			p.call(ctx, "", proto.MethodShutdown, nil, nil, &Trace{Start: time.Now()})
		}, p.Kill)
	}
	s.publish(st)
}
