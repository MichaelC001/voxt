package sqlitestore

import (
	"strconv"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/store"
)

// At the 10K-row import limit, exercise the store calls made on every
// dictation, including one whose result contains two dictionary terms.
func BenchmarkDictionary10K(b *testing.B) {
	d := openTest(b, b.TempDir()).Dictionary()
	const n = 10000
	at := time.Unix(1700000000, 0)
	for i := range n {
		id := strconv.Itoa(i)
		t := store.Term{ID: id, Term: "term " + id, Enabled: i%13 != 0, CreatedAt: at}
		if i%10 == 0 {
			t.Aliases = []string{"alias " + id, "other " + id}
			t.Group, t.Note = "work", "project name"
		}
		if err := d.Put(ctx, t); err != nil {
			b.Fatal(err)
		}
	}
	list := func(b *testing.B) {
		if ts, err := d.List(ctx, ""); err != nil || len(ts) != n {
			b.Fatalf("got %d terms: %v", len(ts), err)
		}
	}
	b.Run("EditAndReload", func(b *testing.B) {
		t := store.Term{ID: "1", Term: "term 1", Enabled: true, CreatedAt: at}
		for b.Loop() {
			if err := d.Put(ctx, t); err != nil {
				b.Fatal(err)
			}
			list(b)
		}
	})
	list(b)
	b.Run("List", func(b *testing.B) {
		for b.Loop() {
			list(b)
		}
	})
	b.Run("ListAndRecordUses", func(b *testing.B) {
		for b.Loop() {
			list(b)
			if err := d.RecordUses(ctx, []string{"20", "9999", "20"}, at); err != nil {
				b.Fatal(err)
			}
		}
	})
}
