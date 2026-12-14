package omni

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/omni/omnitest"
)

const fakeSession = "0123456789abcdef0123456789abcdef"

func TestLiveHandoff(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{RealtimeSession: fakeSession, Text: "你好。", Echo: true}, nil)
	a := f.asr(t, ASRFast)
	pcm := tone(8*time.Second, 0.3)
	res, err := asr.StreamAll(t.Context(), a, asr.StreamRequest{Hints: []string{"Omni", "Voxt"}}, pcm, asr.Feed{})
	if err != nil || res.Text != "你好。" || res.Duration != 8*time.Second {
		t.Fatalf("live result %+v, %v", res, err)
	}
	eventually(t, "the socket to close", func() bool { return len(f.records("live")) == 1 })
	// A file retry on the same server cannot inherit the live session.
	if _, err := a.Transcribe(t.Context(), asr.FileRequest{Audio: pcm}); err != nil {
		t.Fatal(err)
	}
	finals := f.records("final")
	if len(finals) != 3 || finals[0].Fields["realtime_session"] != "match" || finals[0].Samples != len(pcm)/2 ||
		finals[0].Fields["prompt"] == "" || finals[1].Fields["prompt"] != "" {
		t.Fatalf("Final, echo check and file: %+v", finals)
	}
	for _, r := range finals[1:] {
		if _, ok := r.Fields["realtime_session"]; ok {
			t.Error("replayed the session")
		}
	}
	if f.logged(fakeSession) {
		t.Error("logged the session")
	}
}

func TestLiveHandoffFallback(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, token string
		size        int
	}{
		{"legacy", "", 8 * asr.BytesPerSecond},
		{"malformed", strings.ToUpper(fakeSession), 8 * asr.BytesPerSecond},
		{"short", fakeSession, 8*asr.BytesPerSecond - 2},
		{"segment boundary", fakeSession, 30 * asr.BytesPerSecond},
		{"shorter segment", fakeSession, 10 * asr.BytesPerSecond},
		{"fell behind", fakeSession, maxQueued + 2},
		{"chunks", fakeSession, 10 * asr.BytesPerSecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, omnitest.Opts{RealtimeSession: tc.token}, nil)
			a := f.asr(t, ASRFast)
			switch tc.name {
			case "shorter segment":
				a.spec.ASR.MaxSegment = 10 * time.Second
			case "fell behind":
				a.spec.ASR.MaxSegment = 45 * time.Second // isolate the backlog guard
			case "chunks":
				a.spec.ASR.ChunkSeconds = 8
			}
			st, err := a.Open(t.Context(), asr.StreamRequest{})
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if err := st.Send(make([]byte, tc.size)); err != nil {
				t.Fatal(err)
			}
			if err := st.Finish(); err != nil {
				t.Fatal(err)
			}
			evs := drain(t, st)
			if evs[len(evs)-1].Kind != asr.EventFinal {
				t.Fatalf("events %+v", evs)
			}
			for _, r := range f.records("final") {
				if _, ok := r.Fields["realtime_session"]; ok {
					t.Error("unexpected handoff")
				}
			}
		})
	}
}

func TestLiveHandoffKeepsSocket(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{RealtimeSession: fakeSession, Mode: omnitest.ModeStall}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	st, err := f.asr(t, ASRAccurate).Open(ctx, asr.StreamRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// One sample before rollover is still eligible.
	pcm := tone(30*time.Second, 0.3)
	if err := st.Send(pcm[:len(pcm)-2]); err != nil {
		t.Fatal(err)
	}
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the Final", func() bool { return len(f.records("final")) == 1 })
	ping, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	if err := st.(*live).conn.Ping(ping); err != nil {
		t.Errorf("socket closed before Final: %v", err)
	}
	cancel()
	drain(t, st)
	eventually(t, "the socket to close on cancellation", func() bool { return len(f.records("live")) == 1 })
}

// The realtime segment has rolled over, but the Final still fits one chunk.
func TestLiveHandoffAfterRollover(t *testing.T) {
	t.Parallel()
	f := newFake(t, omnitest.Opts{RealtimeSession: fakeSession, Mode: omnitest.ModeStall}, nil)
	st, err := f.asr(t, ASRFast).Open(t.Context(), asr.StreamRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := st.(*live)
	pcm := tone(45*time.Second, 0.3)
	sent := 0
	for _, part := range asr.Frames(pcm, 15*time.Second, sampleRate) {
		if err := st.Send(part); err != nil {
			t.Fatal(err)
		}
		sent += len(part)
		// A backlog would stop the preview and mask a mistaken handoff.
		eventually(t, "the preview to catch up", func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.previewed == sent
		})
	}
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the Final", func() bool { return len(f.records("final")) == 1 })
	r := f.records("final")[0]
	if _, ok := r.Fields["realtime_session"]; ok || r.Samples != len(pcm)/2 {
		t.Fatalf("want all 45 s without a handoff, got %+v", r)
	}
	eventually(t, "the socket to close while Final is stalled", func() bool { return len(f.records("live")) == 1 })
}

func TestMalformedHandoffAck(t *testing.T) {
	for _, value := range []string{`42`, `false`, `null`, `{}`, `"abcd"`, `"0123456789abcdef0123456789abcdeg"`} {
		var ev realtimeEvent
		if err := json.Unmarshal([]byte(`{"type":"transcription_session.updated","realtime_session":`+value+`}`), &ev); err != nil || ev.handoff() != "" {
			t.Errorf("malformed token must not break the ack: %v", err)
		}
	}
}

// A piece in flight at Finish rules out handoff even if it fails and
// Finish has to resend the whole recording.
func TestLiveHandoffDuringPiece(t *testing.T) {
	t.Parallel()
	for _, fail := range []int{0, 1} {
		f := newFake(t, omnitest.Opts{RealtimeSession: fakeSession, Delay: 100 * time.Millisecond, FailFrom: fail}, nil)
		a := f.asr(t, ASRFast).WithPieces(Pieces{After: 10 * time.Second, Min: time.Second, Target: 11 * time.Second, Max: 3 * time.Second})
		st, err := a.Open(t.Context(), asr.StreamRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Send(tone(11*time.Second, 0.3)); err != nil {
			t.Fatal(err)
		}
		eventually(t, "a piece", func() bool { return len(f.records("final")) > 0 })
		if err := st.Finish(); err != nil {
			t.Fatal(err)
		}
		drain(t, st)
		st.Close()
		finals := f.records("final")
		if len(finals) != 2 || finals[1].Samples < 8*sampleRate {
			t.Fatalf("piece and tail: %+v", finals)
		}
		for _, r := range finals {
			if _, ok := r.Fields["realtime_session"]; ok {
				t.Error("handoff during pieces")
			}
		}
	}
}

// Finish won before the writer picked up the backlog. No socket I/O
// should be attempted (the test deliberately has no socket).
func TestLiveFinishedWriter(t *testing.T) {
	s := &live{ctx: t.Context(), finished: true, out: make(chan []byte, 2), queued: 4}
	s.out <- []byte{0, 1}
	s.out <- []byte{2, 3}
	s.write()
	if s.out != nil || s.queued != 0 || s.previewed != 0 {
		t.Error("queued PCM sent or retained")
	}
}
