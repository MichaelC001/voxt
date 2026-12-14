package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// BenchmarkLongRecording measures one complete ten-minute session, including
// DSP, history and saving the original WAV. Run a compiled test binary with
// -test.benchtime=1x in a fresh process to measure its peak RSS separately.
func BenchmarkLongRecording(b *testing.B) {
	benchmarkRecording(b, 10)
}

// Exercise longer streams without raising the app's capture limit. The
// synthetic source sends all frames even beyond the normal time limit.
func BenchmarkExtendedRecording(b *testing.B) {
	b.Run("30min", func(b *testing.B) { benchmarkRecording(b, 30) })
	b.Run("60min", func(b *testing.B) { benchmarkRecording(b, 60) })
}

func benchmarkRecording(b *testing.B, minutes int) {
	frames := minutes * 600
	prefs := settings.Defaults()
	prefs.Privacy.KeepAudio = true
	prefs.Features.Transcribe.Enhance = false
	prefs.Audio.VAD.Off = true // every input frame must reach the sink
	dir := b.TempDir()
	b.SetBytes(int64(frames * len(frame)))
	b.ReportAllocs()
	for b.Loop() {
		src := &streamProbe{frames: frames, ack: make(chan struct{}), events: make(chan asr.Event, 1)}
		history := &memHistory{dir: dir}
		done := make(chan Snapshot, 1)
		m := New(Config{
			Audio:    src,
			History:  history,
			Settings: func() settings.Settings { return prefs },
			Resolve:  func(context.Context, ModelNeeds, settings.Settings) (Services, error) { return Services{ASR: src}, nil },
			Copy:     func(string) error { return nil },
			OnChange: func(s Snapshot) {
				if s.State.Ended() {
					done <- s
				}
			},
		})
		id, err := m.Start(StartRequest{Kind: store.KindTranscribe, Clipboard: true})
		if err != nil {
			b.Fatal(err)
		}
		select {
		case s := <-done:
			if s.State != Done || s.Timings.Audio != time.Duration(minutes)*time.Minute || s.Timings.Sent != s.Timings.Audio {
				b.Fatalf("incomplete recording: %s, %+v", s.State, s.Timings)
			}
		case <-time.After(30 * time.Second):
			m.Cancel(id)
			b.Fatal("session timeout")
		}
		entries := history.all()
		if len(entries) != 1 || entries[0].Audio == "" {
			b.Fatal("missing recording")
		}
		path := filepath.Join(dir, entries[0].Audio)
		if fi, err := os.Stat(path); err != nil || fi.Size() != int64(44+frames*len(frame)) {
			b.Fatalf("WAV: %v %v", fi, err)
		}
		if err := os.Remove(path); err != nil {
			b.Fatal(err)
		}
	}
}

// The synthetic microphone waits for each send so the feeder keeps up as it
// would in real time. The sink does not keep a second copy of the recording.
type streamProbe struct {
	frames int
	ack    chan struct{}
	events chan asr.Event
	ctx    context.Context
}

func (p *streamProbe) Record(ctx context.Context, id string, _ proto.CaptureParams, emit func(AudioEvent)) (proto.CaptureResult, error) {
	emit(AudioEvent{Started: &proto.CaptureStartedParams{Job: id, SampleRate: asr.SampleRate}})
	for i := range p.frames {
		emit(AudioEvent{PCM: &proto.PCMParams{Job: id, Seq: i, Data: frame}})
		select {
		case <-p.ack:
		case <-ctx.Done():
			return proto.CaptureResult{}, ctx.Err()
		}
	}
	return proto.CaptureResult{Reason: proto.CaptureStopped, Frames: p.frames}, nil
}

func (*streamProbe) Stop(context.Context, string) error { return nil }

func (*streamProbe) Caps() asr.Caps { return asr.Caps{Stream: true} }

func (p *streamProbe) Open(ctx context.Context, _ asr.StreamRequest) (asr.Stream, error) {
	p.ctx = ctx
	return p, nil
}

func (p *streamProbe) Send([]byte) error {
	select {
	case p.ack <- struct{}{}:
		return nil
	case <-p.ctx.Done():
		return p.ctx.Err()
	}
}

func (p *streamProbe) Finish() error {
	p.events <- asr.Event{Kind: asr.EventFinal, Text: "done"}
	return nil
}

func (p *streamProbe) Events() <-chan asr.Event { return p.events }

func (*streamProbe) Close() {}
