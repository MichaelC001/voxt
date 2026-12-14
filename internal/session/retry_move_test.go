package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/recordings"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/store/sqlitestore"
)

func TestRetryFolderChanged(t *testing.T) {
	h, e := retryHarness(t, &fakeFile{text: "hello"}, nil, false)
	to := t.TempDir()
	src, dst := h.hist.AudioPath(e.Audio), filepath.Join(to, e.Audio)
	out, err := h.m.Retry(t.Context(), RetryRequest{Entry: e, OnStage: func(s State) {
		if s == Recognizing {
			if err := os.Rename(src, dst); err != nil {
				t.Fatal(err)
			}
			h.hist.dir = to
			if err := os.WriteFile(src, []byte("unrelated"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}})
	if err != nil || out.Audio != "" || !out.AudioUntil.IsZero() {
		t.Fatalf("retry: %+v, %v", out, err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Errorf("recording left in new folder: %v", err)
	}
	if got, err := os.ReadFile(src); err != nil || string(got) != "unrelated" {
		t.Errorf("old path touched: %q, %v", got, err)
	}
}

func TestRetryReportsReplacedRecording(t *testing.T) {
	h, e := retryHarness(t, &fakeFile{text: "hello"}, nil, false)
	path := h.hist.AudioPath(e.Audio)
	out, err := h.m.Retry(t.Context(), RetryRequest{Entry: e, OnStage: func(s State) {
		if err := os.WriteFile(path, []byte("unrelated"), 0600); err != nil {
			t.Fatal(err)
		}
	}})
	if err == nil || out.Status != store.StatusDone || out.Audio != "" || out.Result != "hello" {
		t.Fatalf("expected a cleanup error after success: %+v, %v", out, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "unrelated" {
		t.Errorf("replacement touched: %q, %v", got, err)
	}
}

type retiringHistory struct {
	store.History
	ready chan struct{}
}

func (h retiringHistory) LockAudioChange() func() {
	close(h.ready)
	return h.History.LockAudioChange()
}

// Retry reaches its write while Move has made its copy but not switched
// folders. Neither the old name nor the new one may survive.
func TestRetryDuringMove(t *testing.T) {
	h, e := retryHarness(t, &fakeFile{text: "hello"}, nil, false)
	ctx := t.Context()
	db, err := sqlitestore.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hs := db.History()
	hs.SetAudioDir(h.hist.dir)
	if err := hs.Put(ctx, e); err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	h.m.cfg.History = retiringHistory{hs, ready}
	to := t.TempDir()
	done := make(chan error, 1)
	_, err = recordings.Move(ctx, hs, to, func() error {
		go func() {
			_, err := h.m.Retry(ctx, RetryRequest{Entry: e})
			done <- err
		}()
		select {
		case <-ready:
		case err := <-done:
			t.Fatalf("retry finished before commit: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("retry did not reach retirement")
		}
		hs.SetAudioDir(to)
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got, err := hs.Get(ctx, e.ID); err != nil || got.Result != "hello" || got.Audio != "" || !got.AudioUntil.IsZero() {
		t.Fatalf("history: %+v, %v", got, err)
	}
	for _, dir := range []string{h.hist.dir, to} {
		if _, err := os.Stat(filepath.Join(dir, e.Audio)); !os.IsNotExist(err) {
			t.Errorf("recording left in %s: %v", dir, err)
		}
	}
}
