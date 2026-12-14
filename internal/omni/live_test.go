package omni

import (
	"bytes"
	"context"
	"encoding/json"
	stdmaps "maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/omni/omnitest"
	"github.com/hehehai/VoxtMini/internal/vad"
)

// drain reads a stream's events until it closes.
func drain(t *testing.T, st asr.Stream) []asr.Event {
	t.Helper()
	var evs []asr.Event
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-st.Events():
			if !ok {
				return evs
			}
			evs = append(evs, ev)
		case <-timeout:
			t.Fatal("the stream did not end")
		}
	}
}

func TestLive(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{Text: "最终文本"}, nil)
	a := f.asr(t, ASRFast)
	st, err := a.Open(context.Background(), asr.StreamRequest{SampleRate: 16000, Lang: "zh", Hints: []string{"VoxtMini"}})
	if err != nil {
		t.Fatal(err)
	}
	pcm := tone(2500*time.Millisecond, 0.3)
	for _, fr := range asr.Frames(pcm, 100*time.Millisecond, 16000) {
		if err := st.Send(fr); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Partials come while the audio does.
	eventually(t, "a partial", func() bool { return len(st.Events()) > 0 })
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	evs := drain(t, st)
	if len(evs) < 2 {
		t.Fatalf("events %+v", evs)
	}
	for _, ev := range evs[:len(evs)-1] {
		if ev.Kind != asr.EventPartial || !strings.HasPrefix(ev.Text, "partial ") {
			t.Errorf("before the final: %+v", ev)
		}
	}
	last := evs[len(evs)-1]
	if last.Kind != asr.EventFinal || last.Text != "最终文本" || last.Result.Model != ASRFast || last.Result.Duration != 2500*time.Millisecond {
		t.Errorf("final %+v", last)
	}
	// The Final got everything sent, with the hint and the bias.
	finals := f.records("final")
	if len(finals) != 1 || finals[0].Samples != 40000 || finals[0].Fields["prompt"] != "VoxtMini" || finals[0].Fields["language"] != "zh" {
		t.Errorf("finals %+v", finals)
	}
	eventually(t, "the live record", func() bool { return len(f.records("live")) == 1 })
	if l := f.records("live")[0]; l.Fields["language"] != "zh" || l.Samples == 0 {
		t.Errorf("live %+v", l)
	}
	if err := st.Send(pcm[:3200]); err == nil {
		t.Error("Send after the end")
	}
	st.Close()
	st.Close()
}

// TestLiveBacklog: audio that waited for the stream to open comes in one
// Send (a slow start, a loaded Mac); the preview still gets all of it, in
// messages the server takes, and shows partials (the fake's: at 1600,
// 17600 and 33600 samples; one message would make one).
func TestLiveBacklog(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{Text: "ok"}, nil)
	st, err := f.asr(t, ASRFast).Open(context.Background(), asr.StreamRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Send(tone(3*time.Second, 0.3)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "three partials", func() bool { return len(st.Events()) >= 3 })
	s := st.(*live)
	eventually(t, "the exact preview length", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.queued == 0 && s.previewed == 30*previewChunk
	})
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	if evs := drain(t, st); evs[2].Text != "partial 21" || evs[len(evs)-1].Kind != asr.EventFinal {
		t.Errorf("events %+v", evs)
	}
	eventually(t, "the live record", func() bool { return len(f.records("live")) == 1 })
	if l := f.records("live")[0]; l.Samples < 33600 {
		t.Errorf("the preview got %d samples", l.Samples)
	}
	st.Close()
}

func TestLiveClose(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{}, func(c *Config) { c.IdleTimeout = 200 * time.Millisecond })
	a := f.asr(t, ASRFast)
	st, err := a.Open(context.Background(), asr.StreamRequest{})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Send(tone(time.Second, 0.3))
	st.Close()
	for _, ev := range drain(t, st) {
		if ev.Kind != asr.EventPartial {
			t.Errorf("after Close: %+v", ev)
		}
	}
	// The lease is back: the idle unload happens.
	eventually(t, "the unload", func() bool { return len(f.records("shutdown")) == 1 })
	if len(f.records("final")) != 0 {
		t.Error("Close ran a Final")
	}
}

func TestLiveCancelled(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{Delay: 5 * time.Second}, nil)
	a := f.asr(t, ASRFast)
	ctx, cancel := context.WithCancel(context.Background())
	st, err := a.Open(ctx, asr.StreamRequest{})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Send(tone(time.Second, 0.3))
	_ = st.Finish()
	time.Sleep(100 * time.Millisecond)
	cancel()
	evs := drain(t, st)
	if last := evs[len(evs)-1]; last.Kind != asr.EventError || asr.KindOf(last.Err) != asr.KindCancelled {
		t.Errorf("last %+v", last)
	}
	st.Close()
}

// TestLiveStreamAll: asr.StreamAll (the end-to-end helpers) over it.
func TestLiveStreamAll(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{Text: "ok"}, nil)
	var partials []string
	res, err := asr.StreamAll(context.Background(), f.asr(t, ASRAccurate), asr.StreamRequest{}, tone(1500*time.Millisecond, 0.3),
		asr.Feed{OnPartial: func(s string) { partials = append(partials, s) }})
	if err != nil || res.Text != "ok" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestVAD(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{}, nil)
	v, err := NewVAD(f.rt, f.model(VADSilero))
	if err != nil {
		t.Fatal(err)
	}
	pcm := append(append(silence(time.Second), tone(time.Second, 0.3)...), silence(time.Second)...)
	segs, err := v.Speech(context.Background(), pcm, 16000)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 1 || segs[0].Start < 15000 || segs[0].Start > 16500 || segs[0].End < 31500 || segs[0].End > 33000 {
		t.Errorf("segments %+v", segs)
	}
	ts := f.records("vad-timestamps")
	if len(ts) != 1 || ts[0].Fields["threshold"] != "0.5" || ts[0].Fields["min_speech_duration_ms"] != "250" ||
		ts[0].Fields["min_silence_duration_ms"] != "100" || ts[0].Fields["speech_pad_ms"] != "30" {
		t.Errorf("request %+v", ts)
	}
	if _, err := v.Speech(context.Background(), pcm, 8000); err == nil {
		t.Error("8 kHz")
	}

	ms, err := v.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var probs []float64
	for _, fr := range asr.Frames(pcm, 100*time.Millisecond, 16000) {
		p, err := ms.Feed(fr)
		if err != nil {
			t.Fatal(err)
		}
		probs = append(probs, p...)
	}
	ms.Close()
	ms.Close()
	if len(probs) != 48000/512 || ms.Chunk() != 512 || ms.Threshold() != 0.5 {
		t.Fatalf("%d probabilities", len(probs))
	}
	speech := 0
	for i, p := range probs {
		if p >= 0.5 {
			speech++
			if i*512 < 15500 || i*512 > 32000 {
				t.Errorf("speech at chunk %d", i)
			}
		}
	}
	if speech < 28 {
		t.Errorf("%d speech chunks", speech)
	}

	// A gate on the model opens at the tone, not before.
	g := vad.NewGate(16000, vad.Params{})
	ms, err = v.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	g.UseModel(ms)
	sent := 0
	for _, fr := range asr.Frames(pcm, 100*time.Millisecond, 16000) {
		sent += len(g.Push(fr))
	}
	if !g.Open() || !g.Heard() || g.ModelErr() != nil || g.Dropped() < 2*(16000-4800-1600) {
		t.Errorf("gate open %v heard %v err %v dropped %d", g.Open(), g.Heard(), g.ModelErr(), g.Dropped())
	}
}

func TestVADFails(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{Mode: omnitest.ModeVADError}, nil)
	v, err := NewVAD(f.rt, f.model(VADSilero))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Speech(context.Background(), tone(time.Second, 0.3), 16000); err == nil {
		t.Error("Speech of a failing server")
	}
	ms, err := v.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	var ferr error
	for _, fr := range asr.Frames(silence(2*time.Second), 100*time.Millisecond, 16000) {
		if _, ferr = ms.Feed(fr); ferr != nil {
			break
		}
	}
	if ferr == nil {
		t.Error("the broken stream did not fail")
	}
}

// A completed piece must not disturb the preview, even if the caller
// reuses the input and the writer is still behind.
func TestLiveQueuedPiece(t *testing.T) {
	s := &live{preview: true, out: make(chan []byte, 2), pc: &pieces{}}
	pcm := append(bytes.Repeat([]byte{0xff}, previewChunk), 1, 2, 3, 4)
	want := bytes.Clone(pcm)
	if err := s.Send(pcm); err != nil {
		t.Fatal(err)
	}
	clear(pcm)
	s.completePiece(previewChunk)
	if !bytes.Equal(s.audio, want[previewChunk:]) || s.queued != len(want) || len(s.out) != 2 {
		t.Fatalf("tail %d, queued %d in %d messages", len(s.audio), s.queued, len(s.out))
	}
	var msg []byte
	for _, part := range [][]byte{want[:previewChunk], want[previewChunk:]} {
		msg = previewMessage(msg, <-s.out)
		var event struct {
			Type  string
			Audio []byte
		}
		if err := json.Unmarshal(msg, &event); err != nil || event.Type != "input_audio_buffer.append" || !bytes.Equal(event.Audio, part) {
			t.Fatalf("bad preview for %d bytes: %v", len(part), err)
		}
	}
}

func TestLiveQueueLimits(t *testing.T) {
	a := &ASR{rt: &Runtime{cfg: Config{Log: func(string, string) {}}}}
	for _, size := range []int{2, maxQueued} {
		s := &live{a: a, preview: true, out: make(chan []byte, 1+size/previewChunk)}
		if err := s.Send(make([]byte, size)); err != nil || !s.preview || s.queued != size {
			t.Fatalf("at limit %d: preview %t, queued %d, err %v", size, s.preview, s.queued, err)
		}
		if err := s.Send([]byte{1, 2}); err != nil || s.preview || s.queued != size || len(s.audio) != size+2 {
			t.Fatalf("over limit %d: preview %t, queued %d, final %d, err %v", size, s.preview, s.queued, len(s.audio), err)
		}
	}
}

// BenchmarkLiveAudio measures Send and the writer's encoding with a drained
// queue, not socket I/O or inference. Simulate one 30 s piece completing
// every 30 s from 60 s. PCM-cap is retained capacity before Finish, not
// peak heap or cumulative allocated bytes (B/op).
func BenchmarkLiveAudio(b *testing.B) {
	frame := make([]byte, previewChunk)
	for _, minutes := range []int{1, 10} {
		b.Run(itoa(minutes)+"min", func(b *testing.B) {
			b.ReportAllocs()
			var retained int
			for b.Loop() {
				s := &live{out: make(chan []byte, 1024), preview: true, pc: &pieces{wake: make(chan struct{}, 1)}}
				var msg []byte
				for i := 1; i <= minutes*600; i++ {
					if err := s.Send(frame); err != nil {
						b.Fatal(err)
					}
					pcm := <-s.out
					msg = previewMessage(msg, pcm)
					n := len(pcm)
					s.mu.Lock()
					s.queued -= n
					s.previewed += n
					if i >= 600 && i%300 == 0 {
						s.completePiece(300 * previewChunk)
					}
					s.mu.Unlock()
				}
				retained = cap(s.audio)
			}
			b.ReportMetric(float64(retained), "PCM-cap")
		})
	}
}

// Compare every partial and the salvage text against sorting and rejoining
// all segments. Later events may revise an earlier segment, even to blank.
func TestAssemblerAgainstRebuild(t *testing.T) {
	t.Parallel()
	var s live
	finals := map[int]string{}
	var last, pending int
	var tail string
	rng := rand.New(rand.NewPCG(41, 9))
	parts := []string{"", "  \n", " hello\t", "wow!", ",", "中文。", "　テスト", "ไทย", "a  b", "𠀀", "�"}
	for i := 1; i <= 1000; i++ {
		index, id := i, rng.IntN(i/4+1)-2
		if i%5 == 0 {
			index = 0
		} else if i%7 == 0 {
			index = i - 2
		}
		text, final := parts[rng.IntN(len(parts))], rng.IntN(3) == 0
		_, done := finals[id]
		fresh := index == 0 || index > last
		last = max(last, index)
		accepted := fresh && (final || !done)
		if accepted && final {
			finals[id] = text
			if pending == id {
				tail = ""
			}
		} else if accepted {
			pending, tail = id, text
		}
		var ordered []string
		for _, k := range slices.Sorted(stdmaps.Keys(finals)) {
			ordered = append(ordered, finals[k])
		}
		want := joinParts(append(ordered, tail))
		got, ok := s.asm.apply(index, id, text, final)
		if salvage := s.Salvage(); salvage != want {
			t.Fatalf("event %d: salvage = %q, want %q", i, salvage, want)
		}
		if !accepted {
			want = ""
		}
		if got != want || ok != accepted {
			t.Fatalf("event %d: partial = %q %t, want %q %t", i, got, ok, want, accepted)
		}
	}
}

// BenchmarkAssembler measures a whole preview: three hypotheses and a
// confirmation per segment. Each event returns the full transcript.
func BenchmarkAssembler(b *testing.B) {
	updates := []string{" This", " This is", " This is a test", " This is a test."}
	for _, n := range []int{1, 500} {
		b.Run("segments="+itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var a assembler
				for id := range n {
					for i, text := range updates {
						a.apply(id*len(updates)+i+1, id, text, i == len(updates)-1)
					}
				}
			}
		})
	}
}
