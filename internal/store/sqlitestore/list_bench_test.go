package sqlitestore

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/store"
)

// Exercise the whole SQLite path, including conversion of the plugin's rows.
func BenchmarkList(b *testing.B) {
	s := openTest(b, b.TempDir())
	at := time.Unix(1700000000, 0)
	for i := range 500 {
		id := strconv.Itoa(i)
		term := store.Term{ID: id, Term: "term " + id, Enabled: true, CreatedAt: at}
		if i%10 == 0 {
			term.Aliases = []string{"alias " + id}
		}
		if err := s.Dictionary().Put(ctx, term); err != nil {
			b.Fatal(err)
		}
		e := entry(id, store.KindTranscribe, at.Add(time.Duration(i)*time.Minute), "draft number "+id, "Draft number "+id+".")
		if err := s.History().Put(ctx, e); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("Dictionary", func(b *testing.B) {
		for b.Loop() {
			if ts, err := s.Dictionary().List(ctx, ""); err != nil || len(ts) != 500 {
				b.Fatalf("got %d terms: %v", len(ts), err)
			}
		}
	})
	b.Run("HistoryPage", func(b *testing.B) {
		for b.Loop() {
			if es, err := s.History().List(ctx, store.HistoryQuery{Limit: 50}); err != nil || len(es) != 50 {
				b.Fatalf("got %d entries: %v", len(es), err)
			}
		}
	})
}

// Compare the old and new inventory reads on the same recorded sessions.
func BenchmarkRecordingInventory(b *testing.B) {
	h := openTest(b, b.TempDir()).History()
	const n = 500
	text := strings.Repeat("example ", 256)
	for i := range n {
		id := strconv.Itoa(i)
		e := entry(id, store.KindTranscribe, time.Unix(int64(i), 0), text, text)
		e.Audio = id + ".wav"
		if err := h.Put(ctx, e); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("ListWithAudio", func(b *testing.B) {
		for b.Loop() {
			if es, err := h.List(ctx, store.HistoryQuery{WithAudio: true}); err != nil || len(es) != n {
				b.Fatalf("got %d entries: %v", len(es), err)
			}
		}
	})
	b.Run("AudioNames", func(b *testing.B) {
		for b.Loop() {
			if names, err := h.AudioNames(ctx); err != nil || len(names) != n {
				b.Fatalf("got %d names: %v", len(names), err)
			}
		}
	})
}
