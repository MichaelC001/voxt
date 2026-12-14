package session

import (
	"context"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/vad"
)

// The voice activity model (Services.VAD: Silero on the Omni runtime)
// finds the speech where it is there; the energy detector stays the
// fallback when there is no model or it fails. Either way the settings'
// VAD.Off turns detection off.

// vadSpeechTimeout bounds the model's look for the speech in a whole
// recording.
const vadSpeechTimeout = 5 * time.Second

// gate is the gate a streaming speech model's audio goes through (the
// leading silence held back), nil when the detection is off; with the
// model's stream detector when there is one (close it at the end).
func (r *run) gate() (*vad.Gate, func()) {
	p, ok := r.vadParams()
	if !ok {
		return nil, func() {}
	}
	g := vad.NewGate(asr.SampleRate, p)
	if r.svc.VAD == nil {
		return g, func() {}
	}
	// The session's context bounds the stream (the model bounds its own
	// start); the recording waits meanwhile, in memory.
	ms, err := r.svc.VAD.Open(r.ctx)
	if err != nil {
		if r.ctx.Err() == nil {
			r.logf("warning", "voice activity model: %v; using the energy detector", err)
		}
		return g, func() {}
	}
	g.UseModel(ms)
	return g, ms.Close
}

// noteGate logs how the stream's detection went.
func (r *run) noteGate(g *vad.Gate) {
	if err := g.ModelErr(); err != nil {
		r.logf("warning", "voice activity model failed during the recording (%v): the energy detector went on", err)
	}
}

// modelSegments distinguishes a successful silence decision (no segments)
// from a model failure, which falls back to the energy detector.
func (r *run) modelSegments(pcm []byte) ([]vad.Segment, bool) {
	ctx, cancel := context.WithTimeout(r.ctx, vadSpeechTimeout)
	defer cancel()
	segs, err := r.svc.VAD.Speech(ctx, pcm, asr.SampleRate)
	if err != nil {
		if r.ctx.Err() == nil {
			r.logf("warning", "voice activity model: %v; using the energy detector", err)
		}
		return nil, false
	}
	return segs, true
}
