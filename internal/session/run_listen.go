package session

import (
	"context"
	"strings"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

type openResult struct {
	st  asr.Stream
	err error
}

func (r *run) openStream(st asr.Streamer) <-chan openResult {
	// Only a receive by listen transfers ownership. A buffered result
	// could strand a stream if the session ended before the receive.
	done := make(chan openResult)
	go func() {
		s, err := st.Open(r.ctx, asr.StreamRequest{SampleRate: asr.SampleRate, Lang: r.speechLang(), Others: r.settings.General.OtherLanguages, Hints: r.hints()})
		select {
		case done <- openResult{s, err}:
		case <-r.ctx.Done():
			if s != nil {
				s.Close()
			}
		}
	}()
	return done
}

// listen records and recognises: the recognised text, or false when the
// session ended (cancelled, failed, too short, nothing heard). Capture,
// resolution and stream opening can finish on either side of Stop. Keep
// one select for all three and retire each channel as it finishes.
func (r *run) listen() (string, bool) {
	cfg := r.m.cfg
	// The recording, at once: the user is speaking already.
	r.heardCh = make(chan struct{})
	capCtx, capCancel := context.WithCancel(r.ctx)
	defer capCancel()
	capDone := r.startCapture(capCtx, capCancel)
	micNote, micLimit := r.micTimers()
	heard, stop := r.heardCh, r.stop
	var (
		stopTimer, modelNote <-chan time.Time
		svcDone              <-chan svcResult
		openDone             <-chan openResult
		stream               asr.Stream
		finals               <-chan streamEnd
		final                streamEnd
		asrStart             time.Time
	)
	// Wait for the microphone's first audio before warming local speech,
	// VAD and language models. Loading several GB of MLX models alongside
	// AVAudioEngine initialization can stall Core Audio for seconds and
	// drop the user's opening words.
	startModels := func() {
		heard, micLimit, micNote = nil, nil, nil
		svcDone = r.startServices(ModelNeeds{Kind: r.req.Kind, Speech: true})
		modelNote = time.After(cfg.WaitNote)
	}
	modelReady := func() {
		modelNote = nil
		r.setWait(WaitNone)
	}
	ctx := r.ctx
	interrupted := func(st asr.Stream) (string, bool) {
		if ctx.Err() == context.DeadlineExceeded {
			r.recognitionFailed = true
			r.endFailed(r.asrProblem(r.ctxErr(ctx)), st)
		} else {
			r.endCancelled(st)
		}
		return "", false
	}
	for {
		select {
		case <-ctx.Done():
			return interrupted(stream)
		case <-heard:
			startModels()
		case <-micLimit:
			micLimit = nil
			if !r.micOn.Load() {
				capCancel()
				r.endFailed(r.micProblem(false), nil)
				return "", false
			}
		case <-micNote:
			micNote = nil
			r.setWait(WaitMic)
		case <-modelNote:
			modelNote = nil
			r.setWait(WaitModel)
		case s := <-svcDone:
			svcDone = nil
			if !r.useServices(s) {
				return "", false
			}
			if capDone != nil {
				r.warmLLM()
			}
			if p := r.lacks(); p != nil {
				r.fail(p)
				return "", false
			}
			if st, ok := r.streamer(); ok {
				openDone = r.openStream(st)
			} else {
				modelReady()
			}
		case o := <-openDone:
			openDone = nil
			if ctx.Err() != nil { // Open raced cancellation or the ASR deadline
				return interrupted(o.st)
			}
			if o.err != nil {
				if o.st != nil {
					o.st.Close()
				}
				if capDone == nil {
					r.recognitionFailed = true
					r.endFailed(r.asrProblem(o.err), nil)
				} else {
					r.fail(r.asrProblem(o.err))
				}
				return "", false
			}
			modelReady()
			stream, finals = o.st, r.feed(o.st)
		case final = <-finals:
			finals = nil // keep an early final until capture finishes
			if final.err != nil {
				r.endFailed(r.asrProblem(final.err), stream)
				return "", false
			}
		case <-stop:
			stop, micLimit = nil, nil
			stopTimer = r.stopCapture()
		case <-stopTimer:
			r.logf("warning", "the recording did not end %v after Stop: discarding the capture job", cfg.StopGrace)
			capCancel()
		case c := <-capDone:
			if !r.recorded(c, stop == nil, stream) {
				return "", false
			}
			asrStart = r.now()
			capDone, stop, stopTimer = nil, nil, nil
			if heard != nil { // a short recording finished before we selected heard
				startModels()
			}
		}
		if capDone == nil && svcDone == nil {
			// The deadline covers a pending stream open and recognition,
			// not service resolution (included in the reported ASR time).
			if ctx == r.ctx {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(r.ctx, cfg.asrLimit(r.audioLen))
				defer cancel()
			}
			if openDone == nil {
				return r.recognize(ctx, asrStart, stream, finals, final)
			}
		}
	}
}

func (r *run) recognize(ctx context.Context, asrStart time.Time, stream asr.Stream, finals <-chan streamEnd, final streamEnd) (string, bool) {
	var salvaged string
	if stream != nil {
		if finals != nil {
			select {
			case final = <-finals:
			case <-ctx.Done():
				final.err = r.ctxErr(ctx)
			}
		}
		if final.err != nil {
			salvaged = r.salvage(stream)
		}
		stream.Close()
	} else if ft, ok := r.svc.ASR.(asr.FileTranscriber); ok {
		pcm, err := r.pcm.read()
		if r.cancelled.Load() {
			r.endCancelled(nil)
			return "", false
		}
		if err != nil {
			r.recognitionFailed = true
			r.endFailed(&Problem{Code: ProblemInternal, Err: err}, nil)
			return "", false
		}
		upload, speech := r.prepare(pcm)
		if speech {
			sent := asr.Duration(upload, asr.SampleRate)
			r.m.update(r, func(s *Snapshot) { s.Timings.Sent = sent })
			final.res, final.err = r.transcribeFile(ctx, ft, upload)
		} else {
			final.silent = true
		}
	} else {
		final.err = &asr.Error{Kind: asr.KindConfig, Detail: "the speech model neither takes a whole recording nor streams"}
	}
	if final.silent {
		r.logf("info", "no speech in %v: nothing sent to %s", r.audioLen.Round(time.Millisecond), r.svc.ASRInfo.ID)
		r.recognitionFailed = true
		r.m.update(r, func(s *Snapshot) { s.Timings.Sent = 0 })
		r.finish(&Problem{Code: ProblemNoSpeech}, "", finishOpts{})
		return "", false
	}
	res, err := final.res, final.err
	if r.cancelled.Load() {
		r.endCancelled(nil)
		return "", false
	}
	asrTime := r.now().Sub(asrStart)
	if err != nil {
		r.recognitionFailed = true
		// The error itself follows in endFailed's line (or the notice's).
		r.logf("warning", "speech model %s (%s) failed after %v (limit %v)", r.svc.ASRInfo.ID, r.svc.ASRInfo.Model, asrTime.Round(time.Millisecond), r.m.cfg.asrLimit(r.audioLen).Round(time.Second))
		if salvaged == "" {
			r.endFailed(r.asrProblem(err), nil, func(s *Snapshot) { s.Timings.ASR = asrTime })
			return "", false
		}
		// The text the stream had, rather than nothing (behavior.md 5.5a).
		r.asrDegraded = &Problem{Code: ProblemASR, Err: err, Degraded: true}
		r.logf("warning", "going on with the text the live session had: %v", err)
		res = asr.Result{Text: salvaged}
	}
	raw := r.withoutEndWord(r.heard(strings.TrimSpace(res.Text)))
	r.logf("info", "recognised %s in %v", r.logText(raw), asrTime.Round(time.Millisecond))
	r.m.update(r, func(s *Snapshot) { s.Raw, s.Partial, s.Timings.ASR = raw, raw, asrTime })
	if raw == "" {
		r.recognitionFailed = true
		r.finish(&Problem{Code: ProblemNoSpeech}, "", finishOpts{})
		return "", false
	}
	return raw, true
}

// salvage is the text a stream whose Final failed had (asr.Salvager:
// its pieces or its preview), else the preview the snapshot shows.
func (r *run) salvage(st asr.Stream) string {
	if sv, ok := st.(asr.Salvager); ok {
		if text := strings.TrimSpace(sv.Salvage()); text != "" {
			return text
		}
	}
	return strings.TrimSpace(r.m.Current().Partial)
}

// transcribeFile sends a whole recording, including on Retry.
func (r *run) transcribeFile(ctx context.Context, ft asr.FileTranscriber, upload []byte) (asr.Result, error) {
	res, err := ft.Transcribe(ctx, asr.FileRequest{Audio: upload, Format: "pcm", SampleRate: asr.SampleRate, Lang: r.speechLang(), Others: r.settings.General.OtherLanguages, Hints: r.hints()})
	if err != nil && ctx.Err() != nil {
		err = r.ctxErr(ctx)
	}
	return res, err
}
