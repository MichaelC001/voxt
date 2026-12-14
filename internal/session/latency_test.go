package session

// An opt-in, headless local-ASR probe. Replay a bundled synthetic clip
// at microphone pace; no microphone, LLM, clipboard, UI or history writes.
import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/eval"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/macx"
	"github.com/hehehai/VoxtMini/internal/omni"
	"github.com/hehehai/VoxtMini/internal/resident"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

type pacedClip []byte

func (pcm pacedClip) Record(ctx context.Context, id string, _ proto.CaptureParams, emit func(AudioEvent)) (proto.CaptureResult, error) {
	const frameBytes = asr.BytesPerSecond / 10
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	frames := 0
	for len(pcm) > 0 {
		select {
		case <-ctx.Done():
			return proto.CaptureResult{}, ctx.Err()
		case <-tick.C:
		}
		if frames == 0 {
			emit(AudioEvent{Started: &proto.CaptureStartedParams{Job: id, SampleRate: asr.SampleRate}})
		}
		n := min(frameBytes, len(pcm))
		emit(AudioEvent{PCM: &proto.PCMParams{Job: id, Seq: frames, Data: pcm[:n:n]}})
		frames++
		pcm = pcm[n:]
	}
	return proto.CaptureResult{Reason: proto.CaptureStopped, Frames: frames}, nil
}

func (pacedClip) Stop(context.Context, string) error { return nil }

func latencyClip(t *testing.T, long bool) eval.Clip {
	t.Helper()
	set, err := eval.Load("../../testdata/eval", true)
	if err != nil {
		t.Fatal(err)
	}
	if !long {
		clip, ok := set.Clip("zh-plain-1")
		if !ok {
			t.Fatal("missing zh-plain-1")
		}
		return clip
	}
	// Keep all three sentences intact. Pad only the end, never cut speech.
	clip := set.Join(eval.Long{ID: "zh-21s", Of: []string{"zh-plain-1", "zh-filler-4", "zh-filler-5"}})
	pad := 21*asr.BytesPerSecond - len(clip.PCM)
	if pad < 0 || pad > asr.BytesPerSecond {
		t.Fatalf("unexpected duration before padding: %v", clip.Duration())
	}
	clip.PCM = append(clip.PCM, make([]byte, pad)...)
	return clip
}

func latencyTail(pcm []byte, raw string) ([]byte, error) {
	if raw == "" {
		return pcm, nil
	}
	ms, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || ms < 1 || ms > 1000 {
		return nil, fmt.Errorf("VOXTMINI_EVAL_TAIL_MS must be an integer from 1 to 1000, got %q", raw)
	}
	out := make([]byte, len(pcm)+int(ms)*asr.BytesPerSecond/1000)
	copy(out, pcm)
	return out, nil
}

func TestLatencyTail(t *testing.T) {
	for _, raw := range []string{"0", "-1", "1001", "1.5", "100ms", "65537"} {
		if _, err := latencyTail(nil, raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, tc := range []struct {
		raw string
		ms  int
	}{{"", 0}, {"1", 1}, {"137", 137}, {"1000", 1000}} {
		// Spare capacity must not be used for the silence.
		source := bytes.Repeat([]byte{42}, 4+asr.BytesPerSecond)
		before := bytes.Clone(source)
		got, err := latencyTail(source[:4], tc.raw)
		want := append(before[:4:4], make([]byte, tc.ms*32)...)
		if err != nil || !bytes.Equal(got, want) || !bytes.Equal(source, before) {
			t.Errorf("%q: got %d bytes, %v; want intact input plus %d ms of silence", tc.raw, len(got), err, tc.ms)
		}
	}
}

func TestLocalPreviewLatency(t *testing.T) {
	fast, whisper := os.Getenv("VOXTMINI_EVAL_ASR_FAST_DIR"), os.Getenv("VOXTMINI_EVAL_WHISPER_DIR")
	if fast == "" && whisper == "" {
		t.Skip("set VOXTMINI_EVAL_ASR_FAST_DIR or VOXTMINI_EVAL_WHISPER_DIR to a local model folder")
	}
	bin, err := omni.Locate("", true)
	if err != nil {
		t.Fatal(err)
	}
	clip := latencyClip(t, os.Getenv("VOXTMINI_EVAL_LATENCY_21S") == "1")
	clip.PCM, err = latencyTail(clip.PCM, os.Getenv("VOXTMINI_EVAL_TAIL_MS"))
	if err != nil {
		t.Fatal(err)
	}
	if fast != "" {
		t.Run(omni.ASRFast, func(t *testing.T) { replayLatency(t, bin, omni.ASRFast, fast, clip) })
	}
	if whisper != "" {
		t.Run(omni.ASRWhisperTurbo, func(t *testing.T) { replayLatency(t, bin, omni.ASRWhisperTurbo, whisper, clip) })
	}
}

// Open returns when the server accepts the realtime session, not when
// it first loads the model. File-only Whisper has no Open or preview.
type timedASR struct {
	*omni.ASR
	opened time.Time
}

func (a *timedASR) Open(ctx context.Context, req asr.StreamRequest) (asr.Stream, error) {
	stream, err := a.ASR.Open(ctx, req)
	a.opened = time.Now()
	return stream, err
}

func replayLatency(t *testing.T, bin, model, dir string, clip eval.Clip) {
	var loaded atomic.Pointer[time.Time]
	rt := omni.NewRuntime(omni.Config{Binary: bin, OnModel: func(e resident.Event) {
		if e.Kind == resident.Loaded {
			now := time.Now()
			loaded.Store(&now)
		}
	}})
	defer rt.Close()
	a, err := omni.NewASR(rt, model, dir)
	if err != nil {
		t.Fatal(err)
	}
	prefs := settings.Defaults()
	prefs.General.MainLanguage = "zh"
	prefs.Features.Transcribe.Enhance = false
	for _, run := range []string{"first", "warm-1", "warm-2"} {
		provider := &timedASR{ASR: a}
		var resolve, first, end time.Time
		done := make(chan Snapshot, 1)
		m := New(Config{
			Audio:    pacedClip(clip.PCM),
			Settings: func() settings.Settings { return prefs },
			Resolve: func(context.Context, ModelNeeds, settings.Settings) (Services, error) {
				resolve = time.Now()
				a.Warm() // as in the app: overlap model loading with speech
				return Services{ASR: provider}, nil
			},
			OnChange: func(s Snapshot) {
				// The Final also sets Partial. Count only a real live preview.
				if s.State == Recording && first.IsZero() && strings.TrimSpace(s.Partial) != "" {
					first = time.Now()
				}
				if s.State.Ended() {
					end = time.Now()
					done <- s
				}
			},
		})
		id, err := m.Start(StartRequest{Kind: store.KindTranscribe, Try: true})
		if err != nil {
			t.Fatal(err)
		}
		var s Snapshot
		select {
		case s = <-done:
		case <-time.After(90 * time.Second):
			m.Cancel(id)
			t.Fatal("session timeout")
		}
		// A failed Final can still end in Done with salvaged preview text.
		if s.State != Done || s.Problem != nil || s.Raw == "" || s.Result != s.Raw || s.Timings.Audio != clip.Duration() {
			t.Fatalf("%s: %s, problem=%v audio=%v raw=%q result=%q", run, s.State, s.Problem, s.Timings.Audio, s.Raw, s.Result)
		}
		sinceStart := func(at time.Time) string {
			if at.IsZero() {
				return "n/a"
			}
			return at.Sub(s.StartedAt).Round(time.Millisecond).String()
		}
		ready := "warm"
		if at := loaded.Load(); at == nil {
			t.Fatal("missing model ready event")
		} else if !at.Before(s.StartedAt) {
			ready = sinceStart(*at)
		}
		score := eval.Compare(clip.Text, s.Raw)
		t.Logf("%s: clip=%s audio=%v sent=%v first-audio=%s resolve=%s ready=%s open=%s first-preview=%s stop=%s after-end=%v edits=%d/%d result=%q",
			run, clip.ID, s.Timings.Audio, s.Timings.Sent, sinceStart(s.HeardAt), sinceStart(resolve), ready,
			sinceStart(provider.opened), sinceStart(first), sinceStart(s.StoppedAt), end.Sub(s.StoppedAt).Round(time.Millisecond), score.Edits(), score.N, s.Result)
		if a.Caps().Stream && first.IsZero() {
			t.Fatal("no live preview before Stop")
		}
		if score.Rate() > 0.25 {
			t.Fatalf("transcript differs too much from synthetic reference %q", clip.Text)
		}
	}
	if raw := os.Getenv("VOXTMINI_EVAL_IDLE_SECONDS"); raw != "" {
		seconds, err := strconv.Atoi(raw)
		if err != nil || seconds <= 0 || seconds >= int(rt.IdleTimeout()/time.Second) {
			t.Fatalf("VOXTMINI_EVAL_IDLE_SECONDS must be positive and shorter than %v", rt.IdleTimeout())
		}
		observeIdle(t, rt, model, time.Duration(seconds)*time.Second)
	}
}

// Sample only the server owned by this replay. No requests during the window.
func observeIdle(t *testing.T, rt *omni.Runtime, model string, window time.Duration) {
	servers := rt.Processes()
	if len(servers) != 1 || servers[0].ID != model {
		t.Fatalf("expected one warm %s server, got %v", model, servers)
	}
	pid := servers[0].PID
	sample := func() (time.Time, time.Duration, macx.ProcMemory) {
		cmd := exec.CommandContext(t.Context(), "/bin/ps", "-p", strconv.Itoa(pid), "-o", "time=")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		out, err := cmd.Output()
		at := time.Now()
		if err != nil {
			t.Fatalf("ps for pid %d: %v", pid, err)
		}
		cpu, err := parseCPUTime(string(out))
		if err != nil {
			t.Fatal(err)
		}
		mem, err := macx.Memory(pid)
		if err != nil {
			t.Fatal(err)
		}
		return at, cpu, mem
	}
	start, cpu, before := sample()
	time.Sleep(window)
	end, total, after := sample()
	if now := rt.Processes(); len(now) != 1 || now[0] != servers[0] || total < cpu {
		t.Fatalf("idle server changed: %v -> %v, CPU %v -> %v", servers, now, cpu, total)
	}
	t.Logf("idle: pid=%d elapsed=%.3fs cpu_delta=%dms rss_bytes=%d->%d footprint_bytes=%d->%d",
		pid, end.Sub(start).Seconds(), (total - cpu).Milliseconds(), before.Resident, after.Resident, before.Footprint, after.Footprint)
}

// macOS ps reports cumulative CPU as minutes:seconds.hundredths.
func parseCPUTime(raw string) (time.Duration, error) {
	parts := regexp.MustCompile(`^(\d+):(?:([0-5]\d):)?([0-5]\d(?:\.\d+)?)$`).FindStringSubmatch(strings.TrimSpace(raw))
	if parts == nil {
		return 0, fmt.Errorf("unexpected ps CPU time %q", raw)
	}
	if parts[2] == "" {
		return time.ParseDuration(parts[1] + "m" + parts[3] + "s")
	}
	return time.ParseDuration(parts[1] + "h" + parts[2] + "m" + parts[3] + "s")
}

func TestParseCPUTime(t *testing.T) {
	for raw, want := range map[string]time.Duration{
		"   0:00.01\n": 10 * time.Millisecond,
		"123:45.67":    123*time.Minute + 45670*time.Millisecond,
		"01:02:03":     time.Hour + 2*time.Minute + 3*time.Second,
	} {
		if got, err := parseCPUTime(raw); err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", raw, got, err, want)
		}
	}
	for _, bad := range []string{"", "1:60.00", "0:01\n0:02", "0:01.x"} {
		if _, err := parseCPUTime(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
