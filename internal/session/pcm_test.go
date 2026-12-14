package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// One helper frame per read: the feeder normally keeps up with the mic.
func BenchmarkPCMBuffer(b *testing.B) {
	for _, seconds := range []int{3, 60, 600} {
		b.Run(fmt.Sprintf("%ds", seconds), func(b *testing.B) {
			ctx := b.Context()
			frames := seconds * 10
			b.SetBytes(int64(frames * len(frame)))
			b.ReportAllocs()
			var retained int
			for b.Loop() {
				pcm := newPCMBuffer(true)
				off := 0
				for range frames {
					pcm.append(frame)
					chunk, _, _ := pcm.next(ctx, off)
					off += len(chunk)
				}
				pcm.close()
				waitSpill(b, pcm)
				retained = len(pcm.blocks) * pcmBlockSize
				if err := pcm.discard(); err != nil {
					b.Fatal(err)
				}
				if off != pcm.size() {
					b.Fatal("missed audio")
				}
			}
			b.ReportMetric(float64(retained), "retained-B")
		})
	}
}

func TestPCMBuffer(t *testing.T) {
	pcm := newPCMBuffer(true)
	first := bytes.Clone(frame)
	pcm.append(first)
	clear(first) // the helper may reuse its input
	chunk, closed, err := pcm.next(t.Context(), 0)
	if err != nil || closed || !bytes.Equal(chunk, frame) || cap(chunk) != len(chunk) {
		t.Fatal("the feeder did not get a protected view of the first frame")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := pcm.next(ctx, len(chunk)); err != context.Canceled {
		t.Fatalf("waiting for audio: %v", err)
	}
	for range 100 {
		pcm.append(quietFrame)
	}
	pcm.close()
	pcm.append(frame) // late events are ignored
	rest := bytes.Repeat(quietFrame, 100)
	checkPCMStream(t, pcm, len(chunk), rest, true)
	if whole, _ := pcm.read(); !bytes.Equal(append(chunk, rest...), whole) {
		t.Fatal("the feed differed from the recording")
	}
}

func TestPCMBlockBoundaries(t *testing.T) {
	pcm := newPCMBuffer(true)
	want := make([]byte, 3*pcmBlockSize+18)
	for i := range want {
		want[i] = byte(i % 251)
	}
	pcm.append(want[:pcmBlockSize-1])
	pcm.append(want[pcmBlockSize-1:]) // straddles three boundaries in one append
	for _, off := range []int{0, pcmBlockSize - 1, pcmBlockSize, 3 * pcmBlockSize, len(want) - 1} {
		checkPCMStream(t, pcm, off, want[off:], false)
	}
	pcm.close()
	if got, closed, err := pcm.next(t.Context(), len(want)); err != nil || !closed || len(got) != 0 {
		t.Fatalf("end: %d bytes, closed %v, err %v", len(got), closed, err)
	}
}

func TestPCMRecording(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "audio")
	pcm := newPCMBuffer(true)
	for _, size := range []int{pcmBlockSize, pcmBlockSize + 16} {
		pcm.append(bytes.Repeat([]byte{byte(size)}, size))
		name := fmt.Sprintf("%d.wav", size)
		want, _ := pcm.read()
		if err := pcm.save(dir, name); err != nil {
			t.Fatal(err)
		}
		pcm.append(frame)
		if err := pcm.save(dir, name); !errors.Is(err, os.ErrExist) {
			t.Fatalf("saving over a recording: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(data, asr.WAV(want, asr.SampleRate)) {
			t.Fatalf("saved recording changed or incomplete: %v", err)
		}
	}
}

func checkPCMStream(t *testing.T, b *pcmBuffer, off int, want []byte, closed bool) {
	t.Helper()
	for len(want) > 0 {
		chunk, end, err := b.next(t.Context(), off)
		if err != nil || end != closed || len(chunk) == 0 || cap(chunk) != len(chunk) || len(chunk) > pcmBlockSize || !bytes.HasPrefix(want, chunk) {
			t.Fatalf("offset %d: got %d bytes, closed %v, err %v", off, len(chunk), end, err)
		}
		want = want[len(chunk):]
		off += len(chunk)
	}
	if closed {
		if chunk, end, err := b.next(t.Context(), off); err != nil || !end || len(chunk) > 0 {
			t.Fatalf("after end: %d bytes, closed %v, err %v", len(chunk), end, err)
		}
	}
}

func waitSpill(t testing.TB, b *pcmBuffer) {
	t.Helper()
	b.mu.Lock()
	done := b.spillDone
	b.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("PCM spill did not finish")
		}
	}
}

func longRecording() []byte {
	p := make([]byte, pcmSpillAt+2*pcmBlockSize+16)
	for i := range p {
		p[i] = byte(i % 251)
	}
	return p
}

func TestPCMSpill(t *testing.T) {
	b := newPCMBuffer(true)
	p := longRecording()
	b.append(p[:pcmSpillAt-2])
	if b.spillDone != nil || b.file != nil {
		t.Fatal("short recording opened a spool")
	}
	b.append(p[pcmSpillAt-2:])
	waitSpill(t, b)
	if b.spillErr != nil || b.file == nil || len(b.blocks) != 1 || b.base+pcmBlockSize < len(p) {
		t.Fatalf("stored %d of %d, %d blocks left: %v", b.base, len(p), len(b.blocks), b.spillErr)
	}
	file := b.file.(*os.File)
	if _, err := os.Stat(file.Name()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("spool still linked: %v", err)
	}
	if info, err := file.Stat(); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("spool not private: %v %v", info, err)
	}
	checkPCMStream(t, b, len(frame), p[len(frame):], false)
	if got, err := b.read(); err != nil || !bytes.Equal(got, p) {
		t.Fatalf("file ASR: %d bytes, %v", len(got), err)
	}
	if err := b.discard(); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("spool not closed: %v", err)
	}
	b.append(frame)
	if b.size() != len(p) || b.blocks != nil {
		t.Fatal("late audio after disposal")
	}
}

// The disk fills partway through a write, after one block succeeded.
type fullSpool struct {
	pcmSpool
	writes int
}

func (f *fullSpool) Write(p []byte) (int, error) {
	f.writes++
	if f.writes == 1 {
		return f.pcmSpool.Write(p)
	}
	n, err := f.pcmSpool.Write(p[:16])
	return n, errors.Join(err, syscall.ENOSPC)
}

func TestPCMSpillFailure(t *testing.T) {
	b := newPCMBuffer(true)
	b.open = func() (pcmSpool, error) {
		f, err := openPCMSpool()
		if err != nil {
			return nil, err
		}
		return &fullSpool{pcmSpool: f}, nil
	}
	p := longRecording()
	b.append(p[:pcmSpillAt])
	waitSpill(t, b)
	b.append(p[pcmSpillAt:])
	b.close()
	if b.base != pcmBlockSize || !errors.Is(b.spillErr, syscall.ENOSPC) {
		t.Fatalf("stored %d bytes: %v", b.base, b.spillErr)
	}
	checkPCMStream(t, b, 0, p, true)
	if got, err := b.read(); err != nil || !bytes.Equal(got, p) {
		t.Fatalf("file ASR: %d bytes, %v", len(got), err)
	}
	dir := t.TempDir()
	if err := b.save(dir, "test.wav"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "test.wav")); err != nil || !bytes.Equal(got, asr.WAV(p, 0)) {
		t.Fatalf("saved %d bytes, %v", len(got), err)
	}
	if err := b.discard(); !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("missing spool error: %v", err)
	}
}

func TestPCMSpillDoesNotBlockCapture(t *testing.T) {
	b := newPCMBuffer(true)
	opening, release := make(chan struct{}), make(chan struct{})
	defer func() {
		close(release)
		if err := b.discard(); !errors.Is(err, os.ErrPermission) {
			t.Errorf("missing open error: %v", err)
		}
	}()
	b.open = func() (pcmSpool, error) { close(opening); <-release; return nil, os.ErrPermission }
	go b.append(make([]byte, pcmSpillAt))
	select {
	case <-opening:
	case <-time.After(5 * time.Second):
		t.Fatal("did not try to open a spool")
	}
	done := make(chan bool, 1)
	go func() {
		b.append(frame)
		got, _, err := b.next(t.Context(), pcmSpillAt)
		done <- err == nil && bytes.Equal(got, frame)
	}()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("live feeder missed audio")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("capture or feeder blocked on I/O")
	}
}

func TestPCMWithoutHistory(t *testing.T) {
	for _, try := range []bool{true, false} {
		r := &run{m: New(Config{History: &memHistory{}}), req: StartRequest{Try: try}, settings: settings.Defaults()}
		r.settings.Privacy.KeepHistory = try
		b := newPCMBuffer(r.inHistory())
		if b.open != nil {
			t.Fatalf("Try=%v: enabled disk spooling", try)
		}
		p := longRecording()
		b.append(p)
		b.close()
		if got, err := b.read(); err != nil || !bytes.Equal(got, p) {
			t.Fatalf("file ASR: %d bytes, %v", len(got), err)
		}
		checkPCMStream(t, b, 0, p, true)
		if b.file != nil || len(b.blocks) > 1 || b.size() != len(p) {
			t.Fatalf("Try=%v: %d blocks retained, %d bytes reported", try, len(b.blocks), b.size())
		}
	}
}

// Hold the service until the original is on disk. Even the first Send
// must then come from the spool.
func stalledPCM(t *testing.T, provider asr.Provider) (*harness, *pcmBuffer, chan struct{}) {
	t.Helper()
	ready := make(chan struct{})
	h := newHarness(t, provider, nil, func(cfg *Config, s *settings.Settings) {
		resolve := cfg.Resolve
		cfg.Resolve = func(ctx context.Context, needs ModelNeeds, s settings.Settings) (Services, error) {
			select {
			case <-ready:
			case <-ctx.Done():
			}
			return resolve(ctx, needs, s)
		}
		s.Privacy.KeepAudio = false
		s.Audio.Clean.Off = true
		s.Audio.VAD.Off = true
	})
	h.audio.voice, h.audio.maxFrame = longRecording(), 1
	id := h.start()
	t.Cleanup(func() { h.m.Cancel(id) })
	h.rec.waitFor(t, "recorded", func(s Snapshot) bool { return s.Timings.Audio > 0 })
	h.m.mu.Lock()
	b := h.m.cur.pcm
	h.m.mu.Unlock()
	waitSpill(t, b)
	if b.base == 0 {
		t.Fatalf("recording not spooled: %v", b.spillErr)
	}
	return h, b, ready
}

func TestPCMSpilledRetry(t *testing.T) {
	stream := &fakeStreamer{silent: true, finalErr: &asr.Error{Kind: asr.KindServer}}
	h, _, ready := stalledPCM(t, stream)
	p := h.audio.voice
	close(ready)
	end := h.rec.wait(t)
	if end.State != Failed || !end.Recording || end.Timings.Audio != pcmDuration(len(p)) {
		t.Fatalf("long recording not kept: %+v", end)
	}
	if !bytes.Equal(stream.streams[0].data, p) {
		t.Fatal("stream differed from the original")
	}
	entries := h.hist.all()
	if len(entries) != 1 || entries[0].Status != store.StatusFailed || entries[0].Audio == "" || entries[0].AudioUntil.IsZero() {
		t.Fatalf("missing retry entry: %+v", entries)
	}
	file := &fakeFile{text: "recovered"}
	h.asr = file
	out, err := h.m.Retry(t.Context(), RetryRequest{Entry: entries[0]})
	if err != nil || out.Result != "recovered" || out.Audio != "" || !bytes.Equal(file.audio, p) {
		t.Fatalf("retry %d bytes: %+v, %v", len(file.audio), out, err)
	}
}

func TestPCMSpilledReadFailure(t *testing.T) {
	file := &fakeFile{text: "unexpected"}
	h, b, ready := stalledPCM(t, file)
	if err := b.file.(*os.File).Truncate(0); err != nil {
		t.Fatal(err)
	}
	close(ready)
	end := h.rec.wait(t)
	if end.State != Failed || end.Problem == nil || end.Problem.Code != ProblemInternal || !errors.Is(end.Problem.Err, io.ErrUnexpectedEOF) || file.calls != 0 {
		t.Fatalf("truncated recording: %+v", end)
	}
	if entries := h.hist.all(); len(entries) != 1 || entries[0].Audio != "" {
		t.Fatalf("published bad recording: %+v", entries)
	}
	if files, err := os.ReadDir(h.hist.dir); err != nil || len(files) != 0 {
		t.Fatalf("left partial WAV: %v, %v", files, err)
	}
}

func TestPCMSpilledCancel(t *testing.T) {
	h, _, _ := stalledPCM(t, &fakeFile{})
	h.m.Cancel(h.m.Current().ID)
	if end := h.rec.wait(t); end.State != Cancelled || len(h.hist.all()) != 0 {
		t.Fatalf("cancelled recording: %+v", end)
	}
	if files, err := os.ReadDir(h.hist.dir); err != nil || len(files) != 0 {
		t.Fatalf("left a file: %v, %v", files, err)
	}
}
