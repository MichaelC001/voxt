package llm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Waits a progress timeout names (CodeTimeout's "wait").
const (
	WaitFirstToken = "first_token" // no delta within Request.FirstTokenTimeout
	WaitStall      = "stall"       // no delta for Request.StallTimeout after the one before
)

// errNoProgress is the cause of an attempt progress ended.
var errNoProgress = errors.New("llm: no progress")

// progress ends an attempt that makes no progress. One timer watches
// the first token, then the gap since the most recent delta.
type progress struct {
	firstToken, stall time.Duration

	mu          sync.Mutex
	ctx         context.Context
	cancel      context.CancelCauseFunc
	timer       *time.Timer
	start, last time.Time
	deltas      int
}

func (p *progress) begin(ctx context.Context) context.Context {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ctx, p.cancel = context.WithCancelCause(ctx)
	p.start, p.deltas = time.Now(), 0
	p.arm(p.firstToken)
	return p.ctx
}

// arm starts, switches or disables the watch (p.mu held).
func (p *progress) arm(d time.Duration) {
	switch {
	case d <= 0:
		if p.timer != nil {
			p.timer.Stop()
			p.timer = nil
		}
	case p.timer == nil:
		ctx := p.ctx
		p.timer = time.AfterFunc(d, func() { p.check(ctx) })
	default:
		p.timer.Reset(d)
	}
}

func (p *progress) check(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Stop and Reset don't wait for a callback already running. Check
	// the original attempt's context and the latest delta under the lock.
	if ctx.Err() != nil || p.timer == nil {
		return
	}
	if p.deltas > 0 {
		if left := p.stall - time.Since(p.last); left > 0 {
			p.timer.Reset(left)
			return
		}
	}
	p.cancel(errNoProgress)
}

func (p *progress) tick() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx == nil || p.ctx.Err() != nil {
		return
	}
	p.deltas++
	p.last = time.Now()
	// Only the first delta can bring the deadline forward. For later
	// ones let check move it back when the timer wakes.
	if p.deltas == 1 {
		p.arm(p.stall)
	}
}

// end stops watching the attempt and returns the wait that ended it, ""
// for none.
func (p *progress) end() (wait string, waited time.Duration, deltas int, elapsed time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.arm(0)
	p.cancel(nil)
	if context.Cause(p.ctx) == errNoProgress {
		if p.deltas == 0 {
			wait, waited = WaitFirstToken, p.firstToken
		} else {
			wait, waited = WaitStall, p.stall
		}
	}
	p.ctx, p.cancel = nil, nil
	return wait, waited, p.deltas, time.Since(p.start)
}

// progressErr is the timeout of an attempt that made no progress: a
// deadline, as the attempt's own timeout is (cause is what the backend
// returned on its cancel).
func progressErr(provider, wait string, waited time.Duration, deltas int, elapsed time.Duration, cause error) *Error {
	e := newErr(CodeTimeout, "provider", provider, "seconds", fmt.Sprintf("%.0f", waited.Seconds()), "wait", wait,
		"deltas", fmt.Sprint(deltas), "elapsed", fmt.Sprintf("%.1f", elapsed.Seconds()))
	e.Err = fmt.Errorf("%w (%v)", context.DeadlineExceeded, cause)
	return e
}
