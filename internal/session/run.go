package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/deliver"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// run is one session. Its fields are the session goroutine's, but for
// what is atomic, a channel or protected by the manager.
type run struct {
	m        *Manager
	id       string
	req      StartRequest
	settings settings.Settings

	ctx       context.Context // the session's: cancelled by Cancel and at the end
	cancel    context.CancelFunc
	cancelled atomic.Bool // explicit Cancel (not internal context cleanup)
	committed bool        // under m.mu: Paste or Copy has started
	stop      chan struct{}
	stopOnce  sync.Once
	pcm       *pcmBuffer

	svc   Services
	terms []store.Term
	scope *termScope
	// changes are what the dictionary replaced in the session's text
	// (spoken), for the history.
	changes []dict.Change
	sc      sceneState // app enhancement (scene.go)
	// target is Translate's target language (a code).
	target string
	// audioLen sets recognition's limit after Stop and on Retry (Config.asrLimit).
	audioLen time.Duration
	// recognitionFailed: the Final failed or found no text; the history
	// entry keeps the recording for a while (keep), for Retry.
	recognitionFailed bool
	// asrDegraded: the Final failed and the session goes on with the
	// text the stream had (listen); its notice wins over a clean-up's.
	asrDegraded *Problem
	// micOn: the microphone gave its first audio (capture.started);
	// heardCh closes then.
	micOn   atomic.Bool
	heardCh chan struct{}
	// dsp and gainDB are what the sound processing did (noteDSP), for a
	// retry's entry.
	dsp    string
	gainDB float64
	// endw watches the recording for the voice end command (endcmd.go);
	// nil when it is off. Set before the recording starts.
	endw *endWatch
}

// streamEnd is a stream's last event: its final result or its error;
// silent when the recording ended with no speech, so nothing was sent
// (the gate held it all) and no result will come.
type streamEnd struct {
	res    asr.Result
	err    error
	silent bool
}

func (r *run) logf(level, format string, args ...any) {
	r.m.cfg.Log(level, "session "+r.id+": "+fmt.Sprintf(format, args...))
}

// logText is a text for the log: itself when the settings allow it, else
// its length.
func (r *run) logText(s string) string {
	if r.settings.Privacy.LogText {
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprintf("%d chars", len([]rune(s)))
}

func (r *run) now() time.Time { return r.m.cfg.Now() }

// firstState is where a session starts: composing with its text,
// reading the selection (Translate), else recording.
func (r *run) firstState() State {
	switch {
	case r.req.Text != nil:
		return Composing
	case r.req.Kind == store.KindTranslate && r.canSelect():
		return Reading
	}
	return Recording
}

// canSelect says whether the session reads the selection: Translate and
// Rewrite with a selector, not a try, not a follow-up, in an app that is
// not VoxtMini.
func (r *run) canSelect() bool {
	cfg := r.m.cfg
	t := r.req.Target
	return cfg.Select != nil && !r.req.Try && len(r.req.Previous) == 0 && t.PID != 0 && (cfg.Self == 0 || t.PID != cfg.Self) &&
		(r.req.Kind == store.KindTranslate || r.req.Kind == store.KindRewrite)
}

// main is the session's goroutine: the selection, recording,
// recognition, composition, delivery, history.
func (r *run) main() {
	defer r.cancel()
	kind := r.req.Kind
	switch kind {
	case store.KindTranscribe, store.KindTranslate, store.KindRewrite:
	default:
		r.fail(&Problem{Code: ProblemUnsupported, Err: fmt.Errorf("unknown feature %q", kind)})
		return
	}
	r.logf("info", "start %s in %s", kind, r.req.Target.BundleID)

	if t := r.req.Text; t != nil {
		if r.awaitServices() {
			r.write(r.spoken(strings.TrimSpace(t.Raw)), t.Selection)
		}
		return
	}
	var selDone chan string
	switch {
	case kind == store.KindTranslate && r.canSelect():
		sel := r.readSelection()
		if r.ctx.Err() != nil {
			r.endCancelled(nil)
			return
		}
		if sel != "" {
			if r.awaitServices() {
				r.write("", sel)
			}
			return
		}
		r.m.update(r, func(s *Snapshot) {
			s.State = Recording
			if r.req.MicPrompt {
				s.Waiting = WaitPermission
			}
		})
	case kind == store.KindRewrite && r.canSelect():
		selDone = make(chan string, 1)
		go func() { selDone <- r.readSelection() }()
	}

	r.pcm = newPCMBuffer(r.inHistory())
	defer func() {
		if err := r.pcm.discard(); err != nil {
			r.logf("warning", "spooling the recording: %v", err)
		}
	}()
	raw, ok := r.listen()
	if !ok {
		return
	}
	text := r.spoken(raw)
	if kind == store.KindTranscribe {
		r.transcribe(text)
		return
	}
	var sel string
	if selDone != nil {
		select {
		case sel = <-selDone:
		case <-r.ctx.Done():
			r.endCancelled(nil)
			return
		}
	}
	r.write(text, sel)
}

// finishOpts say how a result is delivered: card, when set, sends it to
// the answer card without trying to insert it (the reason it shows
// there); replace replaces the selection, only in the app it was made in
// (deliver.Request.Replace).
type finishOpts struct {
	card    deliver.Reason
	replace bool
}

// sessionText lets deliver check focus and sanitize the paste first.
// Only calling the helper to paste commits the session to delivery.
type sessionText struct {
	deliver.TextIO
	r *run
}

func (io sessionText) Paste(ctx context.Context, p proto.PasteParams) (proto.PasteResult, error) {
	if !io.r.commitDelivery() {
		return proto.PasteResult{}, context.Canceled
	}
	return io.TextIO.Paste(ctx, p)
}

// finish delivers result (unless it is a try or empty), keeps the
// history entry and ends the session.
func (r *run) finish(problem *Problem, result string, o finishOpts) {
	cfg := r.m.cfg
	result = r.written(result) // the last guard: the dictionary's terms, any other path
	if r.req.Card {
		o.card = deliver.ReasonCard
	}
	var dres deliver.Result
	var copied bool
	switch {
	case result == "" || r.req.Try:
	case r.req.Clipboard:
		if text := deliver.Sanitize(result); cfg.Copy != nil && text != "" {
			if !r.commitDelivery() {
				r.endCancelled(nil)
				return
			}
			if err := cfg.Copy(text); err != nil {
				r.logf("warning", "copy to clipboard: %v", err)
			} else {
				copied = true
			}
		}
		if !copied {
			dres.Reason = deliver.ReasonFailed
		}
	case o.card != "":
		dres.Reason = o.card
		r.m.update(r, func(s *Snapshot) { s.Result, s.Card = result, true })
	default:
		r.m.update(r, func(s *Snapshot) { s.State, s.Result = Delivering, result })
		press := r.press(o.replace) // app enhancement's auto key
		if r.cancelled.Load() {
			r.endCancelled(nil)
			return
		}
		ctx, cancel := context.WithTimeout(r.ctx, cfg.DeliverTime)
		dres = deliver.Insert(ctx, sessionText{cfg.Text, r}, deliver.Request{Text: result, Target: r.req.Target, Press: press, Self: cfg.Self, Activate: cfg.Activate,
			Replace: o.replace, VerifyMS: deliver.DefaultVerifyMS, KeepClipboard: !r.settings.General.RestoreClipboard})
		cancel()
		if r.cancelled.Load() {
			r.endCancelled(nil)
			return
		}
		if dres.Err != nil {
			r.logf("warning", "insert: %v", dres.Err)
		}
		r.logf("info", "delivery: %s", dres.Diag())
		switch {
		case dres.Reason == deliver.ReasonUnconfirmed || dres.Reason == deliver.ReasonSecureInput:
			r.logf("warning", "pasted into %s, but the text did not show there (%s): the card shows it, the clipboard holds it", dres.To.BundleID, dres.Reason)
		case dres.Inserted && dres.Moved(r.req.Target):
			r.logf("info", "inserted into %s, not %s (the user switched apps; no auto key) in %v", dres.To.BundleID, r.req.Target.BundleID, dres.Elapsed.Round(time.Millisecond))
		case dres.Inserted:
			r.logf("info", "inserted in %v", dres.Elapsed.Round(time.Millisecond))
		default:
			r.logf("info", "not inserted (%s; %s in front) in %v", dres.Reason, dres.Front.BundleID, dres.Elapsed.Round(time.Millisecond))
		}
	}
	if r.asrDegraded != nil && (problem == nil || problem.Degraded) {
		problem = r.asrDegraded
	}
	snap := r.m.Current()
	total := r.now().Sub(snap.StartedAt)
	r.m.end(r, Done, func(s *Snapshot) {
		s.Result, s.Problem = result, problem
		s.Recording = r.keepsRecording()
		s.Inserted, s.Copied = dres.Inserted, copied
		if dres.Inserted {
			s.InsertedInto = dres.To
		}
		s.Card = result != "" && !r.req.Try && !dres.Inserted && !r.req.Clipboard
		s.Delivery = dres.Reason
		s.Timings.Deliver, s.Timings.Total = dres.Elapsed, total
	}, func(s Snapshot) {
		r.keep(s, store.StatusDone)
		r.recordUses(s.Result)
	})
}

// fail ends the session failed before it recorded anything worth keeping.
func (r *run) fail(p *Problem) {
	r.cancel()
	r.m.end(r, Failed, func(s *Snapshot) { s.Problem = p }, nil)
}

// endFailed ends the session failed after it recorded: the entry keeps
// the recording when the settings say so.
func (r *run) endFailed(p *Problem, stream asr.Stream, more ...func(*Snapshot)) {
	if stream != nil {
		stream.Close()
	}
	r.cancel()
	total := r.now().Sub(r.m.Current().StartedAt)
	audio := pcmDuration(r.pcm.size())
	r.m.end(r, Failed, func(s *Snapshot) {
		s.Problem = p
		s.Timings.Total = total
		s.Timings.Audio = audio
		s.Recording = audio >= r.m.cfg.MinRecording && r.keepsRecording()
		for _, fn := range more {
			fn(s)
		}
	}, func(s Snapshot) {
		if audio >= r.m.cfg.MinRecording {
			r.keep(s, store.StatusFailed)
		}
	})
}

func (r *run) endCancelled(stream asr.Stream) {
	if stream != nil {
		stream.Close()
	}
	r.cancel()
	r.m.end(r, Cancelled, nil, nil)
}

// asrProblem classifies a speech model's error.
func (r *run) asrProblem(err error) *Problem {
	return &Problem{Code: ProblemASR, Err: err}
}

func (r *run) ctxErr(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &asr.Error{Kind: asr.KindTimeout, Detail: fmt.Sprintf("no result within %v (%v of audio)", r.m.cfg.asrLimit(r.audioLen), r.audioLen.Round(time.Second)), Retryable: true}
	}
	return &asr.Error{Kind: asr.KindCancelled, Detail: "cancelled"}
}

func (r *run) inHistory() bool {
	return !r.req.Try && r.m.cfg.History != nil && r.settings.Privacy.KeepHistory
}

// keep writes the history entry of an ended session (and its recording),
// when the settings keep history. Not for tries.
func (r *run) keep(s Snapshot, status store.Status) {
	cfg := r.m.cfg
	if !r.inHistory() {
		return
	}
	e := store.Entry{
		ID: r.id, Kind: r.req.Kind, CreatedAt: s.StartedAt, Status: status,
		AppBundle: s.Target.BundleID, AppName: s.Target.Name,
		Result: s.Result, SourceText: s.Selection, TargetLang: s.TargetLanguage,
		ASRProvider: s.ASR.ID, ASRModel: s.ASR.Model, LLMProvider: s.LLM.ID, LLMModel: s.LLM.Model,
		AudioMS: s.Timings.Audio.Milliseconds(), SentMS: s.Timings.Sent.Milliseconds(), ASRMS: s.Timings.ASR.Milliseconds(), LLMMS: s.Timings.LLM.Milliseconds(),
		TotalMS: s.Timings.Total.Milliseconds(), DSP: s.DSP, GainDB: s.GainDB,
	}
	r.saveSpeech(&e, s.Raw)
	if s.Timings.LLM == 0 {
		e.LLMProvider, e.LLMModel = "", ""
	}
	if r.req.Text != nil || s.Timings.Audio == 0 {
		e.ASRProvider, e.ASRModel = "", "" // nothing was recognised
	}
	if m, ok := r.knownScene(); ok {
		e.URLHost = m.Host
		if m.Matched() {
			e.RuleID, e.RuleName, e.RuleSource = m.Group.ID, m.Group.Name, string(m.Source)
		}
	}
	switch {
	case s.Inserted:
		e.Delivery = "insert"
		if to := s.InsertedInto; to.PID != 0 && to.PID != s.Target.PID {
			e.InsertedBundle, e.InsertedName = to.BundleID, to.Name // where it went; the app and the rule stay the start app's
		}
	case s.Copied:
		e.Delivery = "copy"
	case s.Card:
		e.Delivery = "card"
	}
	if s.Problem != nil && s.Problem.Err != nil {
		e.Error = s.Problem.Err.Error()
	}
	var temporary string
	if s.Recording {
		name := r.id + ".wav"
		dir := cfg.History.AudioDir()
		if err := r.pcm.save(dir, name); err != nil {
			r.logf("warning", "keeping the recording: %v", err)
		} else {
			e.Audio = name
			if !r.settings.Privacy.KeepAudio {
				temporary = filepath.Join(dir, name)
				e.AudioUntil = r.now().Add(cfg.AudioRetention)
				r.logf("info", "recognition failed: the recording is kept until %s, for Retry", e.AudioUntil.Format(time.DateTime))
			}
		}
	}
	// A retry copy with no history row would never expire. Leave a
	// recording the user explicitly chose to keep recoverable on disk.
	if r.putHistory(e) != nil && temporary != "" {
		if err := os.Remove(temporary); err != nil {
			r.logf("warning", "removing the untracked recording: %v", err)
		}
	}
}

func (r *run) saveSpeech(e *store.Entry, raw string) {
	e.Corrections = corrections(r.changes)
	if e.Kind == store.KindRewrite {
		e.PromptText = raw // the spoken instruction
	} else {
		e.RawText = raw
	}
}

// A history write outlives the session or retry that made it.
func (r *run) putHistory(e store.Entry) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := r.m.cfg.History.Put(ctx, e)
	if err != nil {
		r.logf("error", "history: %v", err)
	}
	return err
}

// keepsRecording reports whether the session's history entry keeps the
// recording: the settings keep recordings, or recognition failed (for
// a while: Config.AudioRetention). Not for tries.
func (r *run) keepsRecording() bool {
	if !r.inHistory() || r.pcm == nil || r.pcm.size() == 0 {
		return false
	}
	return r.settings.Privacy.KeepAudio || r.recognitionFailed
}

func isHelperErr(err error) bool { return errors.Is(err, core.ErrHelper) }
