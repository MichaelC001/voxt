package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/store"
)

// RetryRequest asks for a history entry to be made again from its
// recording.
type RetryRequest struct {
	Entry store.Entry
	// OnStage is told when recognition (Recognizing) and the language
	// model (Composing) start, on Retry's goroutine; nil: nobody.
	OnStage func(State)
}

// ErrNoRecording: the entry kept no recording to retry.
var ErrNoRecording = errors.New("session: the entry kept no recording")

// Retry makes a history entry again from its recording (behavior.md
// 5.20a): recognition as a whole recording, then the feature's language
// model step with the settings as they are now (Transcribe's clean-up,
// Translate into the entry's target, Rewrite of the entry's selection),
// with the entry's app enhancement group. Nothing is inserted. The entry
// is updated in place: done with its new texts and times, or failed with
// the new error. A success drops a recording kept only for the retry
// (store.Entry.AudioUntil) when the settings keep no recordings. It
// runs beside any session (it never takes the Manager's), blocking; it
// returns the entry as written.
func (m *Manager) Retry(ctx context.Context, req RetryRequest) (store.Entry, error) {
	cfg := m.cfg
	e := req.Entry
	if cfg.History == nil {
		return e, errors.New("session: no history")
	}
	if e.Audio == "" {
		return e, ErrNoRecording
	}
	path := cfg.History.AudioPath(e.Audio)
	before, _ := os.Stat(path) // only a fast path for an unchanged recording
	raw, err := os.ReadFile(path)
	if err != nil {
		return e, fmt.Errorf("%w: %v", ErrNoRecording, err)
	}
	pcm, rate, ch, err := asr.ReadWAV(raw)
	if err != nil || rate != asr.SampleRate || ch != 1 {
		return e, fmt.Errorf("%w: not a 16 kHz mono recording (%v)", ErrNoRecording, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r := &run{m: m, id: e.ID, req: StartRequest{Kind: e.Kind}, settings: cfg.Settings(), ctx: ctx, cancel: cancel,
		audioLen: asr.Duration(pcm, asr.SampleRate), target: e.TargetLang}
	retire := !e.AudioUntil.IsZero() && !r.settings.Privacy.KeepAudio
	var digest [sha256.Size]byte
	if retire {
		// pcm aliases raw. Fingerprint the WAV before processing it.
		digest = sha256.Sum256(raw)
	}
	r.retryScene(e)
	if req.OnStage == nil {
		req.OnStage = func(State) {}
	}
	r.logf("info", "retry of a %s entry: %v of audio", e.Kind, r.audioLen.Round(time.Millisecond))
	start := r.now()
	out, err := r.retry(e, pcm, req.OnStage)
	out.TotalMS = r.now().Sub(start).Milliseconds()
	if err != nil {
		r.logf("warning", "retry failed: %v", err)
		out.Status, out.Error = store.StatusFailed, err.Error()
	} else {
		out.Status = store.StatusDone // Error: a clean-up's failure, the text going on as recognised
		if !out.AudioUntil.IsZero() {
			if retire {
				out.Audio = ""
			}
			out.AudioUntil = time.Time{}
		}
		r.logf("info", "retry done in %v", time.Duration(out.TotalMS)*time.Millisecond)
	}
	if out.Audio == "" {
		// A move must either see and move the recording before we retire
		// it, or start after it has gone. Don't lock during recognition.
		unlock := cfg.History.LockAudioChange()
		defer unlock()
	}
	if perr := r.putHistory(out); perr != nil {
		out.Audio, out.AudioUntil = e.Audio, e.AudioUntil
		if err == nil {
			err = perr
		}
	} else if out.Audio == "" {
		// History now has the result. Look up the recording again: a move
		// during recognition may have copied it into a new folder.
		if cause := removeRetryRecording(cfg.History.AudioPath(e.Audio), before, digest); cause != nil && !errors.Is(cause, os.ErrNotExist) {
			err = fmt.Errorf("removing the temporary recording after retry: %w", cause)
			r.logf("warning", "%v", err)
		}
	}
	return out, err
}

// A move makes a new inode, but never changes the recording's bytes.
// Don't delete an unrelated file that happens to have the same name.
func removeRetryRecording(path string, before os.FileInfo, digest [sha256.Size]byte) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return errors.New("the recording is not a regular file")
	}
	if before != nil && os.SameFile(before, fi) && before.Size() == fi.Size() && before.ModTime().Equal(fi.ModTime()) {
		return os.Remove(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	now, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(fi, now) || !bytes.Equal(h.Sum(nil), digest[:]) {
		return errors.New("the recording was replaced")
	}
	return os.Remove(path)
}

// retryScene decides a retry's app enhancement group from what its entry
// recorded: the app, and the host of a browser's tab.
func (r *run) retryScene(e store.Entry) {
	r.sc.done = make(chan struct{})
	app := proto.App{BundleID: e.AppBundle, Name: e.AppName}
	r.req.Target = app
	global := appctx.Match{Source: appctx.SourceGlobal, App: app}
	cfg := r.m.cfg.Scene
	if cfg == nil || cfg.Rules == nil || e.AppBundle == "" || !r.settings.AppEnhancement.Enabled {
		r.setScene(global, false)
		return
	}
	in := appctx.Context{App: app}
	if e.URLHost != "" {
		in.Browser, in.URL = true, "https://"+e.URLHost
	}
	r.setScene(appctx.Resolve(cfg.Rules(), in, string(e.Kind)), false)
}

// retry returns the entry with its new texts, models and times, or as
// far as it got before the first error.
func (r *run) retry(e store.Entry, pcm []byte, stage func(State)) (store.Entry, error) {
	cfg := r.m.cfg
	s := r.resolveServices(ModelNeeds{Kind: e.Kind, Speech: true})
	if s.err != nil {
		return e, s.err
	}
	svc := s.svc
	r.svc, r.terms = svc, s.terms
	if p := r.lacks(); p != nil {
		return e, p.Err
	}
	ft, ok := svc.ASR.(asr.FileTranscriber)
	if !ok {
		return e, &asr.Error{Kind: asr.KindConfig, Detail: "the speech model does not take a whole recording"}
	}
	stage(Recognizing)
	e.Error = ""
	e.ASRProvider, e.ASRModel = svc.ASRInfo.ID, svc.ASRInfo.Model
	e.LLMProvider, e.LLMModel, e.LLMMS = "", "", 0
	asrStart := r.now()
	upload, speech := r.prepare(pcm)
	e.DSP, e.GainDB = r.dsp, r.gainDB
	if !speech {
		e.SentMS = 0
		return e, errors.New("no speech was heard in the recording")
	}
	e.SentMS = asr.Duration(upload, asr.SampleRate).Milliseconds()
	actx, acancel := context.WithTimeout(r.ctx, cfg.asrLimit(r.audioLen))
	res, err := r.transcribeFile(actx, ft, upload)
	acancel()
	e.ASRMS = r.now().Sub(asrStart).Milliseconds()
	if err != nil {
		return e, err
	}
	raw := r.heard(strings.TrimSpace(res.Text))
	r.logf("info", "retry: recognised %s in %v", r.logText(raw), time.Duration(e.ASRMS)*time.Millisecond)
	if raw == "" {
		return e, errors.New("nothing was recognised in the recording")
	}
	text := r.spoken(raw)
	r.saveSpeech(&e, raw)
	if e.Kind == store.KindTranscribe && !r.enhances() {
		e.Result = r.written(text)
		return e, nil
	}
	stage(Composing)
	llmStart := r.now()
	if e.Kind == store.KindTranscribe {
		e.Result, _, err = r.cleanUp(text)
	} else {
		// Unlike live Translate, a history retry asks only once.
		var ans compose.Answer
		ans, _, err = r.ask(r.writeInput(text, e.SourceText))
		e.Result = strings.TrimSpace(ans.Content)
		if err == nil && e.Result == "" {
			err = errors.New("the language model answered nothing")
		}
	}
	if err != nil && e.Kind == store.KindTranscribe {
		// A failed clean-up still has a usable result and a warning.
		e.Error, err = err.Error(), nil
	} else {
		e.Result = r.written(e.Result)
	}
	e.LLMMS = r.now().Sub(llmStart).Milliseconds()
	e.LLMProvider, e.LLMModel = svc.LLMInfo.ID, svc.LLMInfo.Model
	return e, err
}
