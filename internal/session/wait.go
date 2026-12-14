package session

import (
	"fmt"
	"time"
)

// Wait is what a session waits for before its recording works in full
// (Snapshot.Waiting).
type Wait string

const (
	WaitNone Wait = ""
	// WaitMic: the microphone has given no audio yet (capture.started
	// has not come): what is said meanwhile is not recorded. It takes
	// 150–400 ms; 5.9 s once on 10-20, while three models loaded.
	WaitMic Wait = "mic"
	// WaitModel: the speech model is still starting (its stream is not
	// open, or the services are not resolved): the recording goes on and
	// is sent to it once it is ready, so the live text comes late. Also
	// after Stop, while recognition waits for it.
	WaitModel Wait = "model"
	// WaitPermission: macOS asks the user for the microphone (its
	// permission was not determined when the session started,
	// StartRequest.MicPrompt): the recording starts once they answer.
	// Said at once, and the microphone has no time limit meanwhile.
	WaitPermission Wait = "permission"
)

// slowMic is a microphone start worth a warning in the log.
const slowMic = time.Second

// setWait publishes the startup delay. The first frame and the mic timer
// can race, so check HeardAt under the same lock that publishes it.
func (r *run) setWait(w Wait) {
	r.m.update(r, func(s *Snapshot) {
		if w != WaitMic || s.HeardAt.IsZero() {
			s.Waiting = w
		}
	})
}

// micTimers: show a note after WaitNote from the shortcut, then fail
// after MicStartLimit from capture start. Neither while macOS asks for
// permission: show that at once and let the user take their time.
func (r *run) micTimers() (note, limit <-chan time.Time) {
	if r.req.MicPrompt {
		r.logf("info", "macOS asks for the microphone: the recording starts once the user answers")
		return nil, nil
	}
	left := r.m.cfg.WaitNote - r.now().Sub(r.m.Current().StartedAt)
	if left <= 0 {
		r.setWait(WaitMic)
	} else {
		note = time.After(left)
	}
	return note, time.After(r.m.cfg.MicStartLimit)
}

// heardAudio marks the microphone's first audio (onAudio, on the
// helper's reader goroutine).
func (r *run) heardAudio() {
	if !r.micOn.Swap(true) {
		close(r.heardCh)
	}
}

// micProblem is a recording that never got audio: the microphone did
// not start within the limit, or the user stopped before it did.
func (r *run) micProblem(stopped bool) *Problem {
	after := r.now().Sub(r.m.Current().StartedAt).Round(time.Millisecond)
	err := fmt.Errorf("no audio from the microphone %v after the start", after)
	if stopped {
		err = fmt.Errorf("stopped %v after the start, before the microphone gave any audio", after)
	}
	return &Problem{Code: ProblemMicStart, Err: err}
}
