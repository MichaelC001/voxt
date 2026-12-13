package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// The user's two screenshots (dbff0bc, threads/204-user-1213): a History
// row clicked showed a focus ring and lay over the row under it; a log
// line clicked, then ⌘C, went up over the toolbar, the line under it
// half covered. A row clicked keeps its place: the list's rows start at
// its top, do not overlap, and no focus ring shows for a click.

// rowsInList fails unless rows (their bounds, any order) lie inside list
// from its top and do not overlap.
func rowsInList(t *testing.T, what string, list ui.Rect, rows []ui.Rect) {
	t.Helper()
	if len(rows) < 2 {
		t.Fatalf("%s: %d rows", what, len(rows))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Y < rows[j].Y })
	if rows[0].Y < list.Y-0.5 {
		t.Errorf("%s: the first row at y %.1f, above the list's top %.1f", what, rows[0].Y, list.Y)
	}
	for i := 1; i < len(rows); i++ {
		if prev := rows[i-1]; rows[i].Y < prev.Y+prev.H-0.5 {
			t.Errorf("%s: row %d (y %.1f) overlaps the row above it (y %.1f, h %.1f)", what, i, rows[i].Y, prev.Y, prev.H)
		}
	}
}

// accentOnRow counts the pixels of the accent's hue along the horizontal
// line y of r: a focus ring drawn there.
func accentOnRow(tt *ui.Tester, r ui.Rect, y float32) int {
	img := tt.Image()
	sx := float32(img.Bounds().Dx()) / float32(windowWidth)
	acc := tok(&ui.Theme{}).Accent
	n := 0
	for x := r.X + 2; x < r.X+r.W-2; x++ {
		c := img.RGBAAt(int(x*sx), int(y*sx))
		if d := absd(c.R, acc.R) + absd(c.G, acc.G) + absd(c.B, acc.B); d < 60 {
			n++
		}
	}
	return n
}

func TestHistoryRowClickedKeepsItsPlace(t *testing.T) {
	a, _, tt := newTestApp(t)
	noFullKeyboardAccess(tt)
	seedHistory(t, a)
	a.navigate("/history")
	frames(tt)
	list := a.hist.list
	if len(list) < 3 {
		t.Fatalf("%d entries", len(list))
	}
	first, _ := uitext.EntryTitle(list[0])
	click(t, tt, first)
	frames(tt)
	var rows []ui.Rect
	for _, e := range list[:3] {
		title, _ := uitext.EntryTitle(e)
		n, ok := tt.AccessByRole(ui.RoleButton, title)
		if !ok {
			t.Fatalf("no row %q", title)
		}
		rows = append(rows, n.Bounds)
	}
	l, ok := tt.AccessByRole(ui.RoleList, "")
	if !ok {
		l.Bounds = ui.Rect{X: rows[0].X, Y: rows[0].Y, W: rows[0].W}
	}
	t.Logf("list %+v rows %+v", l.Bounds, rows)
	rowsInList(t, "History", l.Bounds, rows)
	if n := accentOnRow(tt, rows[0], rows[0].Y+1) + accentOnRow(tt, rows[0], rows[0].Y-1) + accentOnRow(tt, rows[0], rows[0].Y-2); n > 20 {
		t.Errorf("a focus ring on the row clicked (%d accent pixels on its top edge)", n)
	}
	// The keys still act on it.
	tt.Key(ui.Cmd, ui.KeyC)
	frames(tt)
	if !strings.Contains(tt.Clipboard(), "Let's move the design review") {
		t.Errorf("⌘C copied %q", tt.Clipboard())
	}
	tt.Key(0, ui.KeyBackspace)
	frames(tt)
	if !a.hist.delAsk {
		t.Error("⌫ asked nothing")
	}
}

func TestLogLineClickedKeepsItsPlace(t *testing.T) {
	a, _, tt := newTestApp(t)
	noFullKeyboardAccess(tt)
	frames(tt)
	a.clearNotices()
	at := time.Date(2026, 12, 13, 14, 12, 0, 0, time.Local)
	long := " AXManualAccessibility on company.thebrowser.Browser (pid 13448, activated): set, and more words to wrap the line"
	for i := 1; i <= 8; i++ {
		msg := fmt.Sprintf("line %d", i)
		if i%2 == 0 {
			msg += long
		}
		a.logs.Append(core.LogEntry{Time: at.Add(time.Duration(i) * time.Second), Source: "app", Message: msg})
	}
	a.navigate("/logs")
	a.logsSource = "app"
	a.logsQuery = "line "
	a.bump()
	frames(tt)
	// The newest line, at the top: a long one, wrapped.
	r, ok := tt.Find("line 8" + long)
	if !ok {
		t.Fatalf("no line 8: %q", firstTexts(tt))
	}
	tt.ClickAt(ui.Point{X: r.X + 20, Y: r.Y + 4})
	frames(tt)
	tt.Key(ui.Cmd, ui.KeyC)
	frames(tt)
	if !strings.Contains(tt.Clipboard(), "line 8") {
		t.Errorf("⌘C copied %q", tt.Clipboard())
	}
	l, ok := tt.AccessByRole(ui.RoleList, i18n.T("Log lines"))
	if !ok {
		t.Fatal("no list")
	}
	var rows []ui.Rect
	for _, r := range a.logSel.rows {
		if b := r.el.Bounds(); b.H > 0 {
			rows = append(rows, b)
		}
	}
	t.Logf("list %+v rows %+v scroll %v", l.Bounds, rows, a.logSel.views[0].scrollState().Y())
	rowsInList(t, "Logs", l.Bounds, rows)
	if n := accentOnRow(tt, l.Bounds, l.Bounds.Y+1) + accentOnRow(tt, l.Bounds, l.Bounds.Y-1); n > 20 {
		t.Errorf("a focus ring on the list (%d accent pixels on its top edge)", n)
	}
}

func absd(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// The lists scroll (#205: Overflow(Clip) in place of a List's Scroll
// stopped them): History's with more entries than show, the wheel over it.
func TestHistoryListScrolls(t *testing.T) {
	a, _, tt := newTestApp(t)
	now := time.Now()
	for i := range 40 {
		e := store.Entry{ID: fmt.Sprintf("01HISTSCROLL%014d", i), Kind: store.KindTranscribe, CreatedAt: now.Add(-time.Duration(i) * time.Minute),
			Status: store.StatusDone, AppName: "Notes", Result: fmt.Sprintf("Entry number %d of the long list.", i), Delivery: "insert"}
		if err := a.lib.store.History().Put(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	a.navigate("/history")
	frames(tt)
	first, ok := tt.AccessByRole(ui.RoleButton, "Entry number 0 of the long list.")
	if !ok {
		t.Fatalf("no first entry: %q", firstTexts(tt))
	}
	tt.Scroll(ui.Point{X: first.Bounds.X + 20, Y: first.Bounds.Y + 10}, 0, 300)
	frames(tt)
	if y := a.scrollOf("page/hist-list").Y(); y < 100 {
		t.Errorf("History did not scroll: y %v", y)
	}
	if n, ok := tt.AccessByRole(ui.RoleButton, "Entry number 0 of the long list."); ok && n.Bounds.Y >= first.Bounds.Y {
		t.Errorf("the first entry did not move up: %v → %v", first.Bounds.Y, n.Bounds.Y)
	}
}

func TestLogListScrolls(t *testing.T) {
	a, tt := logsApp(t, 80)
	x, y := lineAt(t, tt, 80)
	before := a.logSel.views[0].scrollState().Y()
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 300)
	frames(tt)
	if after := a.logSel.views[0].scrollState().Y(); after < before+100 {
		t.Errorf("the log did not scroll: y %v → %v", before, after)
	}
}
