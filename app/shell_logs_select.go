package main

// The logs view's lines, chosen as in Finder (actnowkit's listsel, the
// ActNow family's log-selection spec): a click copies its line, Shift-
// click selects from that line, ⌘-click adds or takes out one, dragging
// selects the lines it passes, ⌘A every line shown and Esc none. Copying
// clears the selection. The context menu (right-click, Control-click)
// copies the line, the selection or every line shown.
//
// The rows' list takes the pointer (HandleInput) and keeps its events for
// the next build, which reads where the rows were as the user acted
// (Bounds: the frame on screen) once it has built them. The list shows the
// newest line first (shell_logs_order.go); copies are in the log's order,
// the oldest first.

import (
	"cmp"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/logs"
	"github.com/hehehai/actnowkit/listsel"
)

// logSelection is the logs view's selection, with the app's state.
type logSelection struct {
	m listsel.Model[uint64] // by core.LogEntry.Seq
	// selRev bumps when selection changes so row styles and header count
	// update without rebuilding the ui.List (which would drop pointer capture).
	selRev *ui.Signal[uint64]
	// rows holds the visible row elements keyed by Seq so pointer
	// handlers can resolve hit-testing from live Bounds().
	rows []logRowRef
	// origin is where the list was in the window, for tests.
	origin ui.Rect
	// views are the page's and the panel's lists (shell_logs_order.go).
	views [2]logListView
	// drag is where the pointer was in the list's box, and the box's
	// height, while a drag selects: for logsAutoScroll.
	drag struct{ x, y, h float32 }
}

func (s *logSelection) selRevSig() *ui.Signal[uint64] {
	if s.selRev == nil {
		s.selRev = ui.NewSignal[uint64](0)
	}
	return s.selRev
}

func (s *logSelection) bumpSel() {
	sig := s.selRevSig()
	sig.Set(sig.Peek() + 1)
}

type logRowRef struct {
	seq uint64
	el  ui.Element
}

// logSeqs are the keys of lines, in their order.
func logSeqs(lines []core.LogEntry) []uint64 {
	out := make([]uint64, len(lines))
	for i, e := range lines {
		out[i] = e.Seq
	}
	return out
}

func entrySeq(e core.LogEntry) uint64 { return e.Seq }

// logsPointer handles the rows list's primary pointer events: click to
// copy, Shift/Cmd-click to extend/toggle, drag to select a range.
func (a *app) logsPointer(c *ui.Context, list ui.Element, o *logListView, lines []core.LogEntry) func(ui.PointerEvent) {
	return func(ev ui.PointerEvent) {
		s := &a.logSel
		if ev.Button != 0 {
			return
		}
		origin := list.Bounds()
		s.origin = origin
		order := logSeqs(lines)
		switch ev.Kind {
		case ui.PointerPress:
			list.Focus()
			seq, ok := s.hit(origin.Y, ev.Y, false)
			if !ok {
				if !s.m.Empty() {
					s.m.Clear()
					s.bumpSel()
				}
				return
			}
			var mods listsel.Mods
			if ev.Mods&ui.Shift != 0 {
				mods |= listsel.Extend
			}
			if ev.Mods&ui.Cmd != 0 {
				mods |= listsel.Toggle
			}
			s.m.Press(seq, ev.X, ev.Y, mods)
			s.drag.x, s.drag.y, s.drag.h = ev.X, ev.Y, origin.H
			s.bumpSel()
		case ui.PointerMove:
			if !s.m.Pressed() {
				return
			}
			seq, ok := s.hit(origin.Y, ev.Y, true)
			changed := s.m.Move(ev.X, ev.Y, seq, ok, order)
			s.drag.x, s.drag.y, s.drag.h = ev.X, ev.Y, origin.H
			if s.m.Dragging() {
				logsAutoScroll(c.Theme(), ev.Y, origin.H, o.scrollState())
			}
			if changed || s.m.Dragging() {
				s.bumpSel()
			}
		case ui.PointerRelease:
			if !s.m.Pressed() {
				return
			}
			if !s.m.Dragging() || ev.X != s.drag.x || ev.Y != s.drag.y {
				seq, ok := s.hit(origin.Y, ev.Y, true)
				s.m.Move(ev.X, ev.Y, seq, ok, order)
			}
			in, k := s.m.Release(order)
			if in == listsel.CopyRow {
				for _, e := range lines {
					if e.Seq == k {
						a.copyLogLines(c, []core.LogEntry{e})
					}
				}
			}
			s.bumpSel()
		case ui.PointerCancel:
			if s.m.Cancel() {
				s.bumpSel()
			}
		}
	}
}

// hit returns the row at y in the list's box (originY is the list's top
// in window coordinates). Above the first row and under the last, clamp
// gives those (a drag's rows); else there is none.
func (s *logSelection) hit(originY, y float32, clamp bool) (uint64, bool) {
	var firstSeq, lastSeq uint64
	var firstTop float32
	found := false
	for _, r := range s.rows {
		b := r.el.Bounds()
		if b.H <= 0 {
			continue
		}
		top := b.Y - originY
		bottom := top + b.H
		if !found {
			firstSeq, firstTop, found = r.seq, top, true
		}
		lastSeq = r.seq
		if y < top {
			return firstSeq, clamp
		}
		if y < bottom {
			return r.seq, true
		}
	}
	if !found {
		return 0, false
	}
	if y < firstTop {
		return firstSeq, clamp
	}
	return lastSeq, clamp
}

// logsAutoScroll scrolls the list (its ScrollState st) while a drag holds
// the pointer within 24 DIPs of its top or bottom edge (or past them),
// faster farther on.
func logsAutoScroll(t *ui.Theme, y, h float32, st *ui.ScrollState) bool {
	if h <= 0 || st == nil {
		return false
	}
	edge := px(t, 24)
	var dy float32
	switch {
	case y < edge:
		dy = y - edge
	case y > h-edge:
		dy = y - (h - edge)
	default:
		return false
	}
	step := min(max(abs32(dy)/3, 2), 24)
	if dy < 0 {
		step = -step
	}
	st.ScrollTo(st.X(), min(max(st.Y()+step, 0), st.MaxY()))
	return true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// copyLogLines copies lines as the log file has them, the oldest first
// whatever order they show in, says how many, and clears the selection.
func (a *app) copyLogLines(c *ui.Context, lines []core.LogEntry) {
	if len(lines) == 0 {
		return
	}
	lines = slices.SortedFunc(slices.Values(lines), func(x, y core.LogEntry) int { return cmp.Compare(x.Seq, y.Seq) })
	c.WriteClipboard(listsel.Text(lines, logs.Format))
	a.toast(i18n.N(len(lines), "Copied %d line", "Copied %d lines", len(lines)))
	a.logSel.m.Clear()
	a.logSel.bumpSel()
}

// logsKeys gives the rows' list ⌘A, ⌘C and Esc while it has the focus
// (on macOS the Edit menu's Copy and Select All route to ⌘C and ⌘A).
func (a *app) logsKeys(c *ui.Context, col ui.Element, lines []core.LogEntry) {
	s := &a.logSel
	col.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputCommand {
			return
		}
		switch ev.Text {
		case "selectAll":
			if len(lines) > 0 {
				s.m.SelectAll(logSeqs(lines))
				s.bumpSel()
			}
		case "copy":
			if !s.m.Empty() {
				a.copyLogLines(c, listsel.Items(&s.m, lines, entrySeq))
			}
		}
	})
	col.OnKey(func(k ui.KeyEvent) bool {
		switch {
		case k.Mods == ui.Cmd && k.Key == ui.KeyA:
			if len(lines) > 0 {
				s.m.SelectAll(logSeqs(lines))
				s.bumpSel()
			}
			return true
		case k.Mods == ui.Cmd && k.Key == ui.KeyC:
			if !s.m.Empty() {
				a.copyLogLines(c, listsel.Items(&s.m, lines, entrySeq))
				return true
			}
		case k.Mods == 0 && k.Key == ui.KeyEscape:
			if s.m.Pressed() || !s.m.Empty() {
				if !s.m.Cancel() {
					s.m.Clear()
				}
				s.bumpSel()
				return true
			}
		}
		return false
	})
}

// logRowMenu is a row's context menu: this line, the lines selected, every
// line shown.
func (a *app) logRowMenu(row ui.Element, e core.LogEntry, lines []core.LogEntry) {
	c := ui.Current()
	row.ContextMenu(func(m *ui.Menu) {
		m.Style(a.popupMotion())
		s := &a.logSel
		m.Item(i18n.T("Copy this line")).OnClick(func() {
			a.copyLogLines(c, []core.LogEntry{e})
		})
		if n := s.m.Count(); n > 0 {
			m.Item(i18n.N(n, "Copy %d selected line", "Copy %d selected lines", n)).Shortcut(ui.Cmd, ui.KeyC).OnClick(func() {
				a.copyLogLines(c, listsel.Items(&s.m, lines, entrySeq))
			})
		}
		m.Item(i18n.T("Copy all lines shown")).OnClick(func() {
			a.copyLogLines(c, lines)
		})
	})
}

// logsCheck is the logs' screenshot run of -tags logscheck builds
// (logs_check.go, scripts/mac-logs-shots.sh); nil in the others.
var logsCheck func(dir string)

// readmeShots is the README's screenshot run of -tags readmeshots builds
// (readme_shots.go, scripts/readme-shots/mac-shots.sh); nil in the
// others.
var readmeShots func(dir string)
