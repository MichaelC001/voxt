package session

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// heldOpen returns a stream even if its context ended during Open.
type heldOpen struct {
	*fakeStream
	entered, release chan struct{}
	closes           int
}

func (*heldOpen) Caps() asr.Caps { return asr.Caps{Stream: true} }

func (s *heldOpen) Open(ctx context.Context, _ asr.StreamRequest) (asr.Stream, error) {
	s.ctx = ctx
	close(s.entered)
	<-s.release
	return s, nil
}

func (s *heldOpen) Close() {
	s.closes++
	s.fakeStream.Close()
}

func TestRecordingStreamOwnership(t *testing.T) {
	for _, tc := range []struct {
		name    string
		end     State
		problem string
	}{
		{"cancel", Cancelled, ""},
		{"short stop", Cancelled, ProblemTooShort},
		{"capture failure", Failed, ProblemHelper},
		{"deadline", Failed, ProblemASR},
	} {
		for _, phase := range []string{"opening", "streaming"} {
			t.Run(tc.name+"/"+phase, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					s := &heldOpen{
						fakeStream: &fakeStream{f: &fakeStreamer{hang: true, silent: true}, events: make(chan asr.Event)},
						entered:    make(chan struct{}), release: make(chan struct{}),
					}
					h := newHarness(t, s, nil, nil)
					if tc.problem == ProblemHelper {
						h.audio.failAt, h.audio.failErr = 5, errHelperForTest
					}
					id := h.start()
					<-s.entered
					if phase == "streaming" {
						close(s.release)
						synctest.Wait() // listen has accepted the stream
					}
					switch tc.problem {
					case "":
						h.m.Cancel(id)
					case ProblemTooShort:
						h.m.Stop(id)
					case ProblemASR:
						h.speak(id, 5)
					}
					end := h.rec.wait(t)
					if phase == "opening" {
						close(s.release) // the session ended without waiting for Open
					}
					synctest.Wait()
					if s.closes != 1 || phase == "opening" && s.sends != 0 {
						t.Errorf("Close called %d times, Send called %d times", s.closes, s.sends)
					}
					var problem string
					if end.Problem != nil {
						problem = end.Problem.Code
					}
					if end.State != tc.end || problem != tc.problem {
						t.Fatalf("end %s: %+v", end.State, end.Problem)
					}
					if tc.problem == ProblemASR && (asr.KindOf(end.Problem.Err) != asr.KindTimeout || !end.Recording) {
						t.Errorf("expected timeout with recording for retry: %+v", end)
					}
				})
			})
		}
	}
}
