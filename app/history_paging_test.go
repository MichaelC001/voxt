package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/store"
)

func seedHistoryRows(t *testing.T, a *app, n int) {
	t.Helper()
	// Ties exercise the store's secondary sort across page boundaries.
	now := time.Now()
	for i := range n {
		id := fmt.Sprintf("ENTRY%04d", i)
		e := store.Entry{ID: id, Kind: store.KindTranscribe, CreatedAt: now, Result: "Result " + id}
		if err := a.lib.store.History().Put(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHistoryPaging(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistoryRows(t, a, 500)
	a.navigate("/history")
	frames(tt)
	t.Logf("500 rows in SQLite: %d entries on first load", len(a.hist.list))

	if len(a.hist.list) != historyPageSize || !has(tt, "Newest 50") {
		t.Fatalf("initial list: %d %q", len(a.hist.list), firstTexts(tt))
	}
	if err := tt.Focus("Result ENTRY0499"); err != nil {
		t.Fatal(err)
	}
	var y float32
	for n := 2 * historyPageSize; n <= historyLimit; n += historyPageSize {
		tt.Key(0, ui.KeyEnd)
		frames(tt)
		if a.scrollOf("page/hist-list").Y() <= y {
			t.Fatalf("scroll did not advance after End at %d rows", n)
		}
		y = a.scrollOf("page/hist-list").Y()
		if len(a.hist.list) != n {
			t.Fatalf("end: got %d want %d", len(a.hist.list), n)
		}
	}
	seq := a.hist.seq
	tt.Key(0, ui.KeyEnd)
	frames(tt)
	if seq != a.hist.seq || a.hist.next != "" || !has(tt, "Newest 500") || !has(tt, "Result ENTRY0000") {
		t.Fatalf("end of list: %q", firstTexts(tt))
	}
	for i, id := range historyIDs(a) {
		if id != fmt.Sprintf("ENTRY%04d", 499-i) {
			t.Fatalf("row %d = %q", i, id)
		}
	}
	// Another entry pushes the oldest out of the capped prefix.
	if err := a.lib.store.History().Put(t.Context(), store.Entry{ID: "NEW", Kind: store.KindTranscribe, CreatedAt: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	a.loadHistory()
	frames(tt)
	if len(a.hist.list) != historyLimit || a.hist.next != "" || a.hist.list[499].ID != "ENTRY0001" || !has(tt, "Newest 500") {
		t.Fatal("exceeded newest 500 cap")
	}
}

func TestHistoryPagingSearch(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistoryRows(t, a, 135)
	a.navigate("/history")
	frames(tt)
	r, ok := tt.Find("Result ENTRY0134")
	if !ok {
		t.Fatal("first row missing")
	}
	tt.Scroll(ui.Point{X: r.X + 10, Y: r.Y + 10}, 0, 10000)
	frames(tt)
	if len(a.hist.list) != 100 || a.scrollOf("page/hist-list").Y() == 0 {
		t.Fatal("wheel did not extend the list")
	}
	// Delay an older page until the user has already started typing.
	var stale func()
	a.postQueue = func(fn func()) { stale = fn }
	a.readHistory(100, historyPageSize)
	a.postQueue = nil
	click(t, tt, "Search the history")
	tt.Type("E")
	stale()
	tt.Type("N")
	tt.Type("TRY00")
	if len(a.hist.list) != 100 || a.hist.filter.Search != "" {
		t.Fatal("read an intermediate query or appended the old page")
	}
	seq := a.hist.seq
	tt.Advance(historySearchDelay)
	frames(tt)
	if a.hist.seq != seq+1 || a.hist.filter.Search != "ENTRY00" || len(a.hist.list) != 50 || a.hist.list[0].ID != "ENTRY0099" || a.scrollOf("page/hist-list").Y() != 0 {
		t.Fatalf("wanted one fresh first page, got %q %v", a.hist.query, historyIDs(a))
	}
	if err := tt.Focus("Result ENTRY0099"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	frames(tt)
	if len(a.hist.list) != 100 || !has(tt, "100 entries") || a.hist.next != "" {
		t.Fatalf("filtered last page %q", firstTexts(tt))
	}
	clickSegment(t, tt, "Feature", 1, 3)
	clickSegment(t, tt, "Feature", 0, 3)
	if len(a.hist.list) != 50 || a.scrollOf("page/hist-list").Y() != 0 {
		t.Fatal("tab did not reset the page")
	}
}

func TestHistoryPagingRefresh(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistoryRows(t, a, 115)
	a.navigate("/history")
	frames(tt)
	h := &a.hist
	h.sel = h.list[49].ID
	hs := a.lib.store.History()
	add := func(id string) {
		if err := hs.Put(t.Context(), store.Entry{ID: id, Kind: store.KindTranscribe, CreatedAt: time.Now().Add(time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	add("NEW1")
	a.historyShown()
	frames(tt)
	if h.selected() == nil || h.sel != "ENTRY0065" || h.list[50].ID != h.sel {
		t.Fatalf("lost open panel after insert: %q", h.sel)
	}
	// Insert again, this time *before* the change notification. A naïve
	// offset would repeat the last key and miss the new head.
	add("NEW2")
	a.readHistory(len(h.list), historyPageSize)
	frames(tt)
	if len(h.list) != 117 || h.list[0].ID != "NEW2" || h.list[116].ID != "ENTRY0000" || h.selected() == nil || !has(tt, "117 entries") {
		t.Fatalf("raced insert: %v", historyIDs(a))
	}
	if err := hs.Delete(t.Context(), h.sel); err != nil {
		t.Fatal(err)
	}
	a.historyShown()
	if h.sel != "" {
		t.Fatal("kept panel for deleted row")
	}
}

func TestHistoryPagingLeave(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistoryRows(t, a, 75)
	a.navigate("/history")
	frames(tt)
	var pending func()
	a.postQueue = func(fn func()) { pending = fn }
	a.readHistory(50, historyPageSize)
	a.postQueue = nil
	a.navigate("/logs")
	frames(tt)
	pending()
	if !a.hist.stale || len(a.hist.list) != 50 || a.hist.cancel != nil {
		t.Fatal("late page landed while away")
	}
	a.navigate("/history")
	frames(tt)
	if a.hist.stale || len(a.hist.list) != 50 || a.hist.next == "" {
		t.Fatal("did not refresh on return")
	}
}

func TestHistoryPagingError(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistoryRows(t, a, 75)
	a.navigate("/history")
	frames(tt)
	// Route just one read to a closed database.
	other, err := openLibrary(testDir(t))
	if err != nil {
		t.Fatal(err)
	}
	other.close()
	lib := a.lib
	a.lib = other
	a.readHistory(50, historyPageSize)
	a.lib = lib
	seq := a.hist.seq
	frames(tt)
	if !has(tt, "Could not read the history.") || len(a.hist.list) != 50 || a.hist.seq != seq {
		t.Fatal("failed page erased rows or retried automatically")
	}
	click(t, tt, "Try again")
	if a.hist.err != "" || a.hist.next == "" {
		t.Fatal("retry failed")
	}
}

func TestHistoryPagingLeaveBeforeBuild(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistory(t, a)
	var pending func()
	a.postQueue = func(fn func()) { pending = fn }
	a.navigate("/history")
	a.postQueue = nil
	a.navigate("/logs")
	pending()
	frames(tt)
	if !a.hist.stale || len(a.hist.list) > 0 || a.hist.cancel != nil {
		t.Fatal("unmounted history accepted a late read")
	}
	a.navigate("/history")
	frames(tt)
	if !has(tt, "4 entries") {
		t.Fatal("did not load history on return")
	}
}

func TestHistoryPagingJumpFromHome(t *testing.T) {
	a, _, tt := newTestApp(t)
	hs := a.lib.store.History()
	now := time.Now()
	// Only successful results make it into Home, but History pages all entries.
	for i := 1; i <= historyLimit+1; i++ {
		e := store.Entry{ID: fmt.Sprintf("JUMP%04d", i), Kind: store.KindTranscribe, CreatedAt: now.Add(-time.Duration(i) * time.Second), Status: store.StatusFailed}
		if i == historyPageSize+1 || i >= historyLimit {
			e.Status, e.Result = store.StatusDone, "Result "+e.ID
		}
		if err := hs.Put(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
	home, err := readHome(t.Context(), hs, now, true)
	if err != nil || len(home.recent) != 3 {
		t.Fatalf("recent results: %+v, %v", home, err)
	}
	h := &a.hist
	for _, i := range []int{1, 2, 0} {
		a.navigate("/home")
		e := home.recent[i]
		a.openHistoryEntry(e)
		frames(tt)
		if i == 2 {
			if h.selected() != nil || h.sel != "" || len(h.list) != historyLimit {
				t.Fatalf("kept an entry outside the cap: %q, %d rows", h.sel, len(h.list))
			}
			continue
		}
		if h.sel != e.ID || h.entry(e.ID) == nil || !has(tt, "Entry details") {
			t.Fatalf("did not open %q: selection %q, %d rows", e.ID, h.sel, len(h.list))
		}
		if i == 0 && (len(h.list) != 2*historyPageSize || h.next == "") {
			t.Fatalf("loaded %d rows instead of stopping on the second page", len(h.list))
		}
	}
}

func TestHistoryPagingSearchKeepsPanel(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistory(t, a)
	seedHistoryRows(t, a, historyPageSize)
	h := &a.hist
	r := &fakeRec{}
	h.play.open = func(string) (recPlayer, error) { return r, nil }
	h.query = "Thursday"
	a.navigate("/history")
	click(t, tt, "Let's move the design review to Thursday afternoon.")
	click(t, tt, "Play")
	h.ask.input = "My draft"
	checkPanel := func() {
		t.Helper()
		a.bump() // unrelated redraw while a read is still outstanding
		frames(tt)
		if !has(tt, "Entry details") || h.sel != histInserted || !r.playing || h.ask.input != "My draft" {
			t.Fatalf("selection %q, playing %v, draft %q", h.sel, r.playing, h.ask.input)
		}
	}
	// Clearing the search moves the entry to page two. Hold each reply in turn.
	var reply func()
	a.postQueue = func(fn func()) { reply = fn }
	h.query = ""
	a.loadHistory()
	checkPanel()
	reply()
	checkPanel()
	a.postQueue = nil
	reply()
	checkPanel()
	if h.entry(histInserted) == nil {
		t.Fatal("did not load the selected entry")
	}
	h.query = "Anna"
	a.loadHistory()
	frames(tt)
	if h.sel != "" || !r.closed || h.ask.input != "" {
		t.Fatal("kept panel after filtering out the selection")
	}
}
