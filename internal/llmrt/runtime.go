package llmrt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/llmrt/wire"
	"github.com/hehehai/VoxtMini/internal/resident"
)

// Runtime supervises voxtmini-llm. Nothing runs until the first call;
// goroutine-safe.
type Runtime struct {
	cfg    Config
	events *resident.Queue // Config.OnModel's

	mu       sync.Mutex // guards the fields below
	status   Status
	proc     *proc         // the running process; nil when none
	starting chan struct{} // closed when the current start ends; nil when none
	stopping chan struct{} // closed after shutdown clears the process and its status
	idle     *time.Timer
	inFlight int // calls between ensure and their end
	stopped  bool
	// mismatch: the process speaks another protocol; it is not started
	// again (rebuild it).
	mismatch string
	// held is the model the process holds (resident.go), heldBytes the
	// memory it reported then; work counts the calls using a model.
	held      string
	heldBytes int64
	work      int
	tracker   resident.Tracker
	// tunings are the user's overrides by model id (SetTuning).
	tunings map[string]Tuning
}

// New returns a Runtime for cfg.
func New(cfg Config) *Runtime {
	cfg.defaults()
	return &Runtime{cfg: cfg, events: newEvents(cfg), status: Status{State: Stopped, Since: time.Now()}}
}

// Status returns a snapshot (memory only).
func (r *Runtime) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.status
	if st.Model != nil {
		m := *st.Model
		st.Model = &m
	}
	return st
}

// log hands a line to Config.Log.
func (r *Runtime) log(level core.Severity, msg string) {
	if r.cfg.Log != nil {
		r.cfg.Log(core.LogEntry{Time: time.Now(), Level: level, Source: LogSource, Message: msg})
	}
}

// Call sends one request, starting the process first when none runs, and
// returns its raw result. Errors: *wire.Error for an error response;
// ErrUnavailable when the process cannot start; ErrExited when it died;
// ctx's error when ctx ended (a chat is cancelled first).
func (r *Runtime) Call(ctx context.Context, method string, params any, notify func(wire.Message)) (json.RawMessage, error) {
	p, err := r.ensure(ctx)
	if err != nil {
		return nil, err
	}
	defer r.release()
	return p.call(ctx, method, params, notify)
}

// ready reports whether new calls may use the process (r.mu held).
func (r *Runtime) ready() bool {
	return r.proc != nil && r.status.State == Ready && !r.stopped && r.stopping == nil
}

// ensure returns a ready process, starting one (or waiting for the one
// starting), and counts the caller in flight (release ends it).
func (r *Runtime) ensure(ctx context.Context) (*proc, error) {
	for {
		r.mu.Lock()
		switch {
		case r.stopped:
			r.mu.Unlock()
			return nil, ErrStopped
		case r.mismatch != "":
			r.mu.Unlock()
			return nil, fmt.Errorf("%w: %s", ErrUnavailable, r.mismatch)
		case r.ready():
			r.inFlight++
			r.cancelIdle()
			p := r.proc
			r.mu.Unlock()
			return p, nil
		case r.starting != nil || r.stopping != nil:
			wait := r.starting
			if wait == nil {
				wait = r.stopping
			}
			r.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		// Start one; others wait for it.
		done := make(chan struct{})
		r.starting = done
		r.mu.Unlock()
		err := r.start()
		r.mu.Lock()
		r.starting = nil
		close(done)
		r.mu.Unlock()
		if err != nil {
			return nil, err
		}
	}
}

// release ends a call; the last one arms the idle timer.
func (r *Runtime) release() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inFlight--
	if r.inFlight > 0 || !r.ready() {
		return
	}
	r.armIdle(r.proc)
}

// cancelIdle also invalidates a callback already waiting for r.mu.
func (r *Runtime) cancelIdle() {
	if r.idle != nil {
		r.idle.Stop()
		r.idle = nil
	}
}

// armIdle stops p after the idle timeout, from now (r.mu held).
func (r *Runtime) armIdle(p *proc) {
	r.cancelIdle()
	d := r.cfg.IdleTimeout
	if d < 0 {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(d, func() {
		r.mu.Lock() // read timer only after its assignment
		r.idleStop(p, timer)
	})
	r.idle = timer
}

// IdleTimeout is how long the process stays without a call (< 0: until
// Stop).
func (r *Runtime) IdleTimeout() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg.IdleTimeout
}

// SetIdleTimeout changes how long the process stays without a call: d <
// 0 until Stop, 0 DefaultIdleTimeout. An unused process counts it from
// now; one in use, from the end of its last call.
func (r *Runtime) SetIdleTimeout(d time.Duration) {
	if d == 0 {
		d = DefaultIdleTimeout
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cfg.IdleTimeout == d {
		return
	}
	r.cfg.IdleTimeout = d
	if r.ready() && r.inFlight == 0 {
		r.armIdle(r.proc)
	}
}

// idleStop stops p only for the current timer (takes ownership of r.mu).
func (r *Runtime) idleStop(p *proc, timer *time.Timer) {
	if r.idle != timer || r.proc != p || !r.unused() {
		r.mu.Unlock()
		return
	}
	d := r.cfg.IdleTimeout
	r.shutdownLocked(Stopped, "")
	r.log(core.SeverityInfo, fmt.Sprintf("voxtmini-llm unused for %s: stopped it", d))
}

// unused is the condition for both idle and memory-pressure stops (r.mu held).
func (r *Runtime) unused() bool {
	return r.ready() && r.work == 0 && r.inFlight == 0 && !r.proc.busy()
}

// start spawns a process and handshakes; on success it is r.proc, Ready.
func (r *Runtime) start() error {
	if r.cfg.Bin == "" {
		r.fail(BinName + " was not found: build it (scripts/build-llm.sh), or set VOXTMINI_LLM")
		return fmt.Errorf("%w: %s not found", ErrUnavailable, BinName)
	}
	p, err := r.startProc()
	if err != nil {
		r.fail(err.Error())
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	r.mu.Lock()
	r.proc = p
	r.status.State, r.status.PID, r.status.Since, r.status.Err = Starting, p.PID(), time.Now(), ""
	r.status.Hello, r.status.Model = nil, nil
	r.status.Starts++
	if r.stopped { // Stop during startProc
		r.shutdownLocked(Stopped, "")
		return ErrStopped
	}
	r.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), r.cfg.HelloTimeout)
	defer cancel()
	raw, err := p.call(ctx, wire.MethodHello, wire.HelloParams{Protocol: wire.Version, App: r.cfg.AppVersion}, nil)
	var hello wire.HelloResult
	if err == nil {
		err = json.Unmarshal(raw, &hello)
	}
	var we *wire.Error
	switch {
	case err == nil && hello.Protocol != wire.Version:
		err = fmt.Errorf("it speaks protocol %d; want %d", hello.Protocol, wire.Version)
		fallthrough
	case errors.As(err, &we) && we.Code == wire.CodeProtocolMismatch:
		r.mu.Lock()
		r.mismatch = "version mismatch: rebuild " + BinName + " (" + err.Error() + ")"
		r.mu.Unlock()
	}
	if err != nil {
		msg := "llm.hello failed: " + err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			msg = fmt.Sprintf("voxtmini-llm did not answer llm.hello within %s", r.cfg.HelloTimeout)
		}
		r.mu.Lock()
		if r.stopped || r.stopping != nil || r.status.State == Stopped {
			r.mu.Unlock()
			return ErrStopped
		}
		r.shutdownLocked(Failed, msg)
		return fmt.Errorf("%w: %s", ErrUnavailable, msg)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.proc != p || r.stopped || r.stopping != nil {
		return ErrStopped
	}
	r.status.State, r.status.Since, r.status.Hello = Ready, time.Now(), &hello
	return nil
}

// fail marks the runtime failed without a process.
func (r *Runtime) fail(msg string) {
	r.mu.Lock()
	r.status.State, r.status.Err, r.status.PID, r.status.Since = Failed, msg, 0, time.Now()
	r.mu.Unlock()
	r.log(core.SeverityError, msg)
}

// exited is the end of process p (proc.end).
func (r *Runtime) exited(p *proc, msg string) {
	r.mu.Lock()
	if r.proc != p || r.stopping != nil { // shutdown owns an intentional exit
		r.mu.Unlock()
		return
	}
	r.gone(p)
	r.cancelIdle()
	r.status.PID, r.status.Hello, r.status.Model, r.status.Since = 0, nil, nil, time.Now()
	if tail := p.Tail.String(); tail != "" {
		msg += "\n" + tail
	}
	r.status.State, r.status.Err = Failed, msg
	r.mu.Unlock()
	r.log(core.SeverityError, msg)
}

// shutdownLocked takes ownership of r.mu. Claim the process before unlocking
// for I/O: new calls must wait for both the exit and its status update.
func (r *Runtime) shutdownLocked(state State, msg string) {
	p := r.proc
	if p == nil {
		r.mu.Unlock()
		return
	}
	if done := r.stopping; done != nil {
		r.mu.Unlock()
		<-done
		return
	}
	r.stopping = make(chan struct{})
	r.cancelIdle()
	r.mu.Unlock()
	p.Shutdown(p.exited, func(ctx context.Context) {
		p.call(ctx, wire.MethodShutdown, nil, nil)
	}, func() { p.kill("did not exit after llm.shutdown") })
	r.mu.Lock()
	r.gone(p)
	r.status.State, r.status.Err, r.status.PID, r.status.Since = state, msg, 0, time.Now()
	r.status.Hello, r.status.Model = nil, nil
	close(r.stopping)
	r.stopping = nil
	r.mu.Unlock()
	if msg != "" {
		r.log(core.SeverityError, msg)
	}
}

// Stop stops the process (the app quits); later calls fail with
// ErrStopped.
func (r *Runtime) Stop() {
	r.mu.Lock()
	r.stopped = true
	r.shutdownLocked(Stopped, "")
}

// Unload stops the process if one runs, freeing its model's memory (a
// model about to be deleted). The next call starts a new one.
func (r *Runtime) Unload() {
	r.mu.Lock()
	r.shutdownLocked(Stopped, "")
}

// Load loads m ahead of its first chat (a warm-up).
func (r *Runtime) Load(ctx context.Context, m wire.Model) (wire.LoadResult, error) {
	raw, err := r.modelCall(ctx, m, wire.MethodLoad, wire.LoadParams{Model: m, CacheLimitMB: r.cfg.CacheLimitMB}, nil)
	var res wire.LoadResult
	if err == nil {
		err = json.Unmarshal(raw, &res)
	}
	if err == nil {
		r.noteModel(&res.Model, res.Memory)
	}
	return res, err
}

// Memory asks a running process for its model and memory; without one it
// returns the zero value (it starts nothing).
func (r *Runtime) Memory(ctx context.Context) (wire.StatusResult, error) {
	r.mu.Lock()
	running := r.ready()
	r.mu.Unlock()
	if !running {
		return wire.StatusResult{}, nil
	}
	raw, err := r.Call(ctx, wire.MethodStatus, nil, nil)
	var res wire.StatusResult
	if err == nil {
		err = json.Unmarshal(raw, &res)
	}
	if err == nil {
		r.noteModel(res.Model, res.Memory)
	}
	return res, err
}

// noteModel keeps what the process said is loaded, and its memory.
func (r *Runtime) noteModel(m *wire.Model, mem wire.Memory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m != nil {
		c := *m
		r.status.Model = &c
	} else {
		r.status.Model = nil
	}
	r.status.Memory = mem
}
