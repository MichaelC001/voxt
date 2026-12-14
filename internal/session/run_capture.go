package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
)

type capResult struct {
	res proto.CaptureResult
	err error
}

func (r *run) startCapture(ctx context.Context, cancel context.CancelFunc) <-chan capResult {
	cfg := r.m.cfg
	capDone := make(chan capResult, 1)
	if ec := r.settings.Features.EndCommand; ec.On {
		p, _ := r.vadParams()
		r.endw = newEndWatch(EndWord(r.settings, cfg.Locale()), p, func() {
			r.logf("info", "voice end command: stopping after %d ms of silence", EndSilence)
			r.m.Stop(r.id)
		})
	}
	go func() {
		c := r.capture(ctx, cancel)
		r.pcm.close()
		capDone <- c
	}()
	return capDone
}

func (r *run) capture(ctx context.Context, cancel context.CancelFunc) capResult {
	cfg := r.m.cfg
	devices := r.settings.Audio.Devices
	if r.req.DeviceOverride != nil {
		resolved, matched, err := resolveDeviceOverride(ctx, cfg.Devices, r.req.DeviceOverride, devices, cfg.devicePollInterval())
		if err != nil {
			return capResult{err: err}
		}
		devices = resolved
		if matched.ID != "" {
			r.logf("info", "device override %q matched %s (%s)", r.req.DeviceOverride.Query, matched.Name, matched.ID)
		} else {
			r.logf("warning", "device override %q not found; falling back to configured devices", r.req.DeviceOverride.Query)
		}
	}
	params := proto.CaptureParams{Devices: devices, SampleRate: asr.SampleRate, MaxSeconds: cfg.MaxRecording.Seconds()}
	// Record delivers events in order before returning. Keep a rejection
	// here, not in context.Cause: StopGrace may have cancelled first.
	strict := r.req.DeviceOverride.FailMode()
	var rejected error
	res, err := cfg.Audio.Record(ctx, r.id, params, func(ev AudioEvent) {
		if rejected != nil {
			return
		}
		if strict {
			if st := ev.Started; st != nil && st.FellBack {
				rejected = r.rejectDevice(st)
				cancel()
				return
			}
			if ev.PCM != nil && !r.micOn.Load() {
				return // no audio until capture.started confirms the input
			}
		}
		r.onAudio(ev)
	})
	if rejected != nil {
		err = rejected
	}
	return capResult{res, err}
}

func (r *run) rejectDevice(st *proto.CaptureStartedParams) error {
	r.m.update(r, func(s *Snapshot) {
		s.DeviceID, s.Device, s.FellBack = st.Device, st.DeviceName, st.FellBack
	})
	reason := st.FallbackReason
	if reason == "" {
		reason = "fell back to another microphone"
	}
	return &proto.Error{
		Code:    proto.CodeDeviceUnavailable,
		Message: fmt.Sprintf("microphone %q unavailable: %s", r.req.DeviceOverride.Query, reason),
	}
}

// onAudio handles the recording's events (on the helper's reader
// goroutine: it must not block).
func (r *run) onAudio(ev AudioEvent) {
	switch {
	case ev.PCM != nil:
		r.pcm.append(ev.PCM.Data)
		if r.endw != nil {
			r.endw.audio(ev.PCM.Data)
		}
	case ev.Started != nil:
		st, at := ev.Started, r.now()
		r.m.update(r, func(s *Snapshot) {
			s.HeardAt, s.DeviceID, s.Device, s.FellBack = at, st.Device, st.DeviceName, st.FellBack
			if s.Waiting != WaitModel {
				s.Waiting = WaitNone
			}
		})
		r.heardAudio()
		r.logf("debug", "the microphone (%s) gave its first audio %v after the start (helper: %.0f ms)", st.DeviceName,
			at.Sub(r.m.Current().StartedAt).Round(time.Millisecond), st.StartMS)
		if st.FellBack {
			r.logf("warning", "recording from %s: %s", st.DeviceName, st.FallbackReason)
		}
	case ev.Level != nil:
		v := Level(ev.Level.RMS)
		r.m.update(r, func(s *Snapshot) {
			if len(s.Levels) == Bars {
				copy(s.Levels, s.Levels[1:])
				s.Levels[Bars-1] = v
			} else {
				s.Levels = append(s.Levels, v)
			}
		})
	case ev.Restarted != nil:
		r.logf("warning", "the input restarted (%s, attempt %d)", ev.Restarted.Reason, ev.Restarted.Attempt)
	}
}

// stopCapture gives capture.stop a grace period to return the last frames.
func (r *run) stopCapture() <-chan time.Time {
	cfg, at := r.m.cfg, r.now()
	r.m.update(r, func(s *Snapshot) {
		s.StoppedAt = at
		// Without audio stay recording until capture answers, so the
		// stop sound does not precede a failure's.
		if r.micOn.Load() {
			s.State = Recognizing
		}
	})
	go func() {
		ctx, cancel := context.WithTimeout(r.ctx, cfg.StopGrace)
		defer cancel()
		if err := cfg.Audio.Stop(ctx, r.id); err != nil {
			r.logf("warning", "capture.stop: %v", err)
		}
	}()
	return time.After(cfg.StopGrace)
}

// recorded checks the capture before waiting for any outstanding model
// work. A stopped job discarded after StopGrace can still have audio.
func (r *run) recorded(captured capResult, stopped bool, stream asr.Stream) bool {
	if r.cancelled.Load() {
		r.endCancelled(stream)
		return false
	}
	var pe *proto.Error
	discarded := stopped && (errors.Is(captured.err, context.Canceled) || errors.As(captured.err, &pe) && pe.Code == proto.CodeCancelled)
	if captured.err != nil && !discarded {
		r.endFailed(ProblemOf(captured.err), stream)
		return false
	}
	size := r.pcm.size()
	if size == 0 && !r.micOn.Load() {
		p := r.micProblem(stopped)
		r.logf("info", "recorded nothing (capture: %q, %d frames, %d restarts)", captured.res.Reason, captured.res.Frames, captured.res.Restarts)
		r.endFailed(p, stream)
		return false
	}
	r.audioLen = pcmDuration(size)
	r.m.update(r, func(s *Snapshot) {
		s.State = Recognizing
		if s.StoppedAt.IsZero() {
			s.StoppedAt = r.now()
		}
		s.Timings.Audio = r.audioLen
	})
	first := time.Duration(captured.res.FirstFrameMS * float64(time.Millisecond))
	r.logf("info", "recorded %v (%s, %d frames, %d restarts, first audio after %v from %s)", r.audioLen.Round(time.Millisecond), captured.res.Reason,
		captured.res.Frames, captured.res.Restarts, first.Round(time.Millisecond), r.m.Current().Device)
	if first > slowMic {
		r.logf("warning", "the microphone gave its first audio %v after the start: what was said before is not in the recording", first.Round(time.Millisecond))
	}
	if r.audioLen < r.m.cfg.MinRecording {
		if stream != nil {
			stream.Close()
		}
		r.m.end(r, Cancelled, func(s *Snapshot) { s.Problem = &Problem{Code: ProblemTooShort} }, nil)
		return false
	}
	return true
}
