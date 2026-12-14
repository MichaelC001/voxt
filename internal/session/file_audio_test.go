package session

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/dsp"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/vad"
)

// Use the same 100 ms frames for every run. Pauses are long enough for
// the energy detector to cut and fade several spans in a long recording.
func fileRecording(t testing.TB, seconds int) *pcmBuffer {
	t.Helper()
	pcm := newPCMBuffer(true)
	t.Cleanup(func() {
		if err := pcm.discard(); err != nil {
			t.Error(err)
		}
	})
	for i := range seconds * 10 {
		if n := i % 100; n >= 8 && n < 78 {
			pcm.append(quietVoice)
		} else {
			pcm.append(quietFrame)
		}
	}
	pcm.close()
	waitSpill(t, pcm)
	return pcm
}

// BenchmarkFileAudio covers the file path after Stop, including the
// contiguous read, DSP and energy VAD. No recognition model or network.
func BenchmarkFileAudio(b *testing.B) {
	for _, seconds := range []int{3, 60, 600} {
		b.Run(fmt.Sprintf("%ds", seconds), func(b *testing.B) {
			r := run{m: New(Config{}), settings: settings.Defaults(), pcm: fileRecording(b, seconds)}
			b.SetBytes(int64(seconds * asr.BytesPerSecond))
			b.ReportAllocs()
			for b.Loop() {
				pcm, err := r.pcm.read()
				if err != nil {
					b.Fatal(err)
				}
				upload, speech := r.prepare(pcm)
				if !speech || len(upload) == 0 || len(upload) >= len(pcm) {
					b.Fatal("expected trimmed speech")
				}
			}
		})
	}
}

func TestFileAudioParity(t *testing.T) {
	for _, seconds := range []int{3, 60, 180} {
		r := run{m: New(Config{}), settings: settings.Defaults(), pcm: fileRecording(t, seconds)}
		pcm, err := r.pcm.read()
		if err != nil {
			t.Fatal(err)
		}
		orig := bytes.Clone(pcm)
		up, ok := r.prepare(pcm)
		dp, _ := r.dspParams()
		vp, _ := r.vadParams()
		f := dsp.ProcessFile(orig, asr.SampleRate, dp, vp)
		want := vad.Compact(f.PCM, asr.SampleRate, f.Analysis, vp)
		if !ok || !bytes.Equal(up, want.PCM) || &up[0] != &pcm[0] {
			t.Fatalf("%ds: wrong audio or working buffer not reused", seconds)
		}
		got, err := r.pcm.read()
		if err != nil || !bytes.Equal(got, orig) {
			t.Fatal("corrupt original", err)
		}
	}
}

// rawDetector checks the audio at the point the model actually receives it.
type rawDetector struct {
	*fakeVAD
	heard []byte
}

func (v *rawDetector) Speech(ctx context.Context, pcm []byte, rate int) ([]vad.Segment, error) {
	v.heard = bytes.Clone(pcm)
	return v.fakeVAD.Speech(ctx, pcm, rate)
}

func TestFileModelBeforeDSP(t *testing.T) {
	for _, fail := range []bool{false, true} {
		v := &rawDetector{fakeVAD: &fakeVAD{speaks: laterSpeech, failSpeech: fail}}
		r := run{ctx: t.Context(), m: New(Config{}), settings: settings.Defaults(), pcm: fileRecording(t, 10)}
		r.svc.VAD = v
		pcm, err := r.pcm.read()
		if err != nil {
			t.Fatal(err)
		}
		orig := bytes.Clone(pcm)
		up, ok := r.prepare(pcm)
		if !bytes.Equal(orig, v.heard) {
			t.Fatal("model did not get original audio")
		}
		dp, _ := r.dspParams()
		vp, _ := r.vadParams()
		f := dsp.ProcessFile(orig, asr.SampleRate, dp, vp)
		an := f.Analysis
		if !fail {
			an = vad.FromSegments([]vad.Segment{{Start: 50 * frameSamples, End: 55 * frameSamples}}, len(orig)/2, an)
		}
		if !ok || !bytes.Equal(up, vad.Compact(f.PCM, asr.SampleRate, an, vp).PCM) {
			t.Fatalf("model failure=%v: unexpected upload", fail)
		}
	}
}
