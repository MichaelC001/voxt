package session

import (
	"context"
	"testing"

	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/store"
)

// Cancel at exact points around delivery, including while the helper is
// reading focus. A helper can return a writable element despite cancellation.
type cancelText struct {
	*fakeText
	onFocus, onPaste func(context.Context)
}

func (f cancelText) Focus(ctx context.Context) (proto.FocusResult, error) {
	if f.onFocus != nil {
		f.onFocus(ctx)
	}
	return f.fakeText.Focus(ctx)
}

func (f cancelText) Paste(ctx context.Context, p proto.PasteParams) (proto.PasteResult, error) {
	if f.onPaste != nil {
		f.onPaste(ctx)
	}
	return f.fakeText.Paste(ctx, p)
}

func TestCancelBeforeDelivery(t *testing.T) {
	for _, at := range []string{"delivering", "focus", "clipboard", "card", "try"} {
		t.Run(at, func(t *testing.T) {
			h := newHarness(t, &fakeFile{text: "hello"}, nil, nil)
			h.audio.maxFrame = 5
			h.m.SetLast("old")
			h.m.cfg.Copy = func(string) error { t.Error("copied"); return nil }
			h.m.cfg.OnChange = func(s Snapshot) {
				var cancel bool
				switch at {
				case "delivering":
					cancel = s.State == Delivering
				case "card":
					cancel = s.Card && s.Result != ""
				case "clipboard", "try":
					cancel = s.Raw != ""
				}
				if cancel && !s.State.Ended() && !h.m.Cancel(s.ID) {
					t.Error("rejected cancellation")
				}
				h.rec.add(s)
			}
			h.m.cfg.Text = cancelText{fakeText: h.text, onFocus: func(ctx context.Context) {
				if at != "focus" {
					t.Error("checked focus after cancellation")
				}
				if !h.m.Cancel(h.m.Current().ID) || ctx.Err() == nil {
					t.Error("focus still running")
				}
			}}
			_, err := h.m.Start(StartRequest{Kind: store.KindTranscribe, Target: slack, Try: at == "try", Clipboard: at == "clipboard", Card: at == "card"})
			if err != nil {
				t.Fatal(err)
			}
			s := h.rec.wait(t)
			if s.State != Cancelled || s.Problem != nil || s.Card || s.Inserted || s.Result != "" || s.Recording {
				t.Errorf("end %s, result %q, card %t, inserted %t, problem %v", s.State, s.Result, s.Card, s.Inserted, s.Problem)
			}
			if len(h.text.pastes()) != 0 || len(h.hist.all()) != 0 || h.m.Last() != "old" {
				t.Errorf("pasted %v, history %d, last %q", h.text.pastes(), len(h.hist.all()), h.m.Last())
			}
		})
	}
}

func TestCancelDuringDelivery(t *testing.T) {
	for _, at := range []string{"paste", "clipboard"} {
		t.Run(at, func(t *testing.T) {
			h := newHarness(t, &fakeFile{text: "hello"}, nil, nil)
			h.audio.maxFrame = 5
			calls := 0
			lateCancel := func(ctx context.Context) {
				calls++
				if h.m.Cancel(h.m.Current().ID) || ctx.Err() != nil {
					t.Error("interrupted verification or restore")
				}
			}
			h.m.cfg.Text = cancelText{fakeText: h.text, onPaste: lateCancel}
			h.m.cfg.Copy = func(string) error { lateCancel(t.Context()); return nil }
			_, err := h.m.Start(StartRequest{Kind: store.KindTranscribe, Target: slack, Clipboard: at == "clipboard"})
			if err != nil {
				t.Fatal(err)
			}
			s := h.rec.wait(t)
			if calls != 1 || s.State != Done || s.Inserted != (at == "paste") || len(h.hist.all()) != 1 || h.m.Last() != "hello" {
				t.Fatalf("%d calls, end %+v, history %v", calls, s, h.hist.all())
			}
		})
	}
}

// Simulate a concurrent result already selected by the worker when
// Cancel returns. The result must not change the terminal outcome.
func TestCancelBeforeEnd(t *testing.T) {
	p := &Problem{Code: ProblemInternal, Err: context.Canceled}
	for name, end := range map[string]func(*run){
		"resolve":   func(r *run) { r.fail(p) },
		"recognize": func(r *run) { r.endFailed(p, nil) },
		"compose":   func(r *run) { r.endWriteFailed(p, true) },
		"empty":     func(r *run) { r.finish(&Problem{Code: ProblemNoSpeech}, "", finishOpts{}) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, nil, nil, nil)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			r := &run{m: h.m, id: "job", ctx: ctx, cancel: cancel, settings: h.m.cfg.Settings(), pcm: newPCMBuffer(true), recognitionFailed: true}
			for range 5 {
				r.pcm.append(frame)
			}
			r.pcm.close()
			h.m.cur, h.m.snap = r, Snapshot{ID: r.id, State: Recognizing}
			h.m.Cancel(r.id)
			end(r)
			s := h.rec.wait(t)
			if s.State != Cancelled || s.Problem != nil || s.Recording || s.Card || len(h.hist.all()) != 0 || writeFileForTest(t, h.hist.dir, "job.wav") {
				t.Fatalf("end %s, problem %v, recording %t, history %v", s.State, s.Problem, s.Recording, h.hist.all())
			}
		})
	}
}

func TestEndWaitsForHistory(t *testing.T) {
	h := newHarness(t, nil, nil, nil)
	m := h.m
	r := &run{m: m, id: "saving"}
	m.cur, m.snap = r, Snapshot{ID: r.id, State: Composing}
	started, resume := make(chan struct{}), make(chan struct{})
	go m.end(r, Done, func(s *Snapshot) { s.Result = "hello" }, func(Snapshot) {
		close(started)
		<-resume
	})
	<-started
	if cur := m.Current(); cur.State != Composing || m.Last() != "" {
		t.Errorf("published %s, last %q before history", cur.State, m.Last())
	} else {
		if m.Cancel(r.id) {
			t.Error("cancelled committed result")
		}
		m.update(r, func(*Snapshot) { t.Error("late update accepted") })
		if _, err := m.Start(StartRequest{}); err != ErrBusy {
			t.Errorf("Start while saving: %v", err)
		}
	}
	close(resume)
	if s := h.rec.wait(t); s.State != Done || m.Last() != "hello" {
		t.Fatalf("end %+v, last %q", s, m.Last())
	}
}
