package sqlitestore

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/store"
)

// Compare each snapshot with a fresh SQLite read, including the aliases,
// timestamps, enabled flag, group and usage fields sessions depend on.
func TestDictionaryListSnapshots(t *testing.T) {
	d := openTest(t, t.TempDir()).Dictionary()
	check := func() []store.Term {
		t.Helper()
		want, err := d.List(ctx, "shared note")
		if err != nil {
			t.Fatal(err)
		}
		got, err := d.List(ctx, "")
		if err != nil || got == nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("List = %+v, %v; fresh query = %+v", got, err, want)
		}
		return got
	}
	check()
	term := store.Term{ID: "a", Term: "App", Note: "shared note", Aliases: []string{"app one", "app too"}, Enabled: true, Group: "work", Category: "gone"}
	if err := d.Put(ctx, term); err != nil {
		t.Fatal(err)
	}
	for range 2 { // callers own the cold result and the warm one
		got := check()
		got[0].Aliases[0] = "not stored"
		got[0].Term = "edited"
	}
	before := check()
	at := time.Unix(1700000000, 123456789)
	if err := d.RecordUses(ctx, []string{"a", "a", "unknown", ""}, at); err != nil {
		t.Fatal(err)
	}
	if now := check(); before[0].Uses != 0 || now[0].Uses != 1 {
		t.Fatalf("before %+v, now %+v", before, now)
	}
	term.Group, term.Enabled = "", false
	if err := d.Put(ctx, term); err != nil {
		t.Fatal(err)
	}
	check()
	// The first statement still moves terms even with no category to delete.
	if err := d.DeleteCategory(ctx, "gone"); !errors.Is(err, core.ErrNotFound) {
		t.Fatal(err)
	}
	check()
	if err := d.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestDictionaryListOtherConnection(t *testing.T) {
	dir := t.TempDir()
	a, b := openTest(t, dir).Dictionary(), openTest(t, dir).Dictionary()
	if _, err := a.List(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.Put(ctx, store.Term{ID: "a", Term: "App"}); err != nil {
		t.Fatal(err)
	}
	if got, err := a.List(ctx, ""); err != nil || len(got) != 1 {
		t.Fatalf("after external insert: %+v, %v", got, err)
	}
	for _, d := range []store.Dictionary{b, a} {
		if err := d.RecordUses(ctx, []string{"a"}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := a.List(ctx, ""); err != nil || len(got) != 1 || got[0].Uses != 2 {
		t.Fatalf("after external and local uses: %+v, %v", got, err)
	}
}

func TestDictionaryListCancellationAndClose(t *testing.T) {
	s := openTest(t, t.TempDir())
	d := s.Dictionary()
	if _, err := d.List(ctx, ""); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := d.List(cancelled, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled List: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.List(ctx, ""); !errors.Is(err, sqlite.ErrClosed) {
		t.Fatalf("closed List: %v", err)
	}
}

func TestDictionaryListConcurrentUses(t *testing.T) {
	d := openTest(t, t.TempDir()).Dictionary()
	if err := d.Put(ctx, store.Term{ID: "a", Term: "App", Aliases: []string{"ap"}}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 10 {
				got, err := d.List(ctx, "")
				if err != nil || len(got) != 1 || got[0].Aliases[0] != "ap" {
					t.Errorf("List = %+v, %v", got, err)
					return
				}
				got[0].Aliases[0] = "edited"
				if err := d.RecordUses(ctx, []string{"a"}, time.Now()); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if got, err := d.List(ctx, ""); err != nil || len(got) != 1 || got[0].Uses != 40 {
		t.Fatalf("after concurrent uses: %+v, %v", got, err)
	}
}

func TestDictionaryCacheBounds(t *testing.T) {
	ts := make([]store.Term, 20001)
	if cacheableTerms(ts) || !cacheableTerms(ts[:10000]) {
		t.Fatal("row limit")
	}
	text := strings.Repeat("a", 300)
	for i := range ts {
		ts[i].Note, ts[i].Aliases = text, []string{text}
	}
	if cacheableTerms(ts[:10000]) {
		t.Fatal("payload limit")
	}
}
