package main

// The logs' order (the family's log-selection spec, "Order"): the newest
// line first, at the top, so that the view opens on what just happened.
// A list showing its top follows the lines that come: they appear there.
// A list the user scrolled down, reading older lines, keeps them where
// they are as lines come above (ListState keeps its place by the line at
// its top, keyed by Seq), and a pill over its top says how many came since
// it last showed its top; a click goes back there.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// logView is which list: the Logs page's or the panel's, each with its own
// place.
type logView int

const (
	logPage logView = iota
	logPanel
)

func viewOf(panel bool) logView {
	if panel {
		return logPanel
	}
	return logPage
}

// logListView is a list's place.
type logListView struct {
	// scroll is the list's offset (TrackScroll): 0 at the top. A drag
	// near the edges moves it (logsAutoScroll).
	scroll *ui.ScrollState
	// seen is the newest line the list showed at its top: the lines
	// after it are new to the user.
	seen uint64
	// lastTop is the newest Seq in the previous build so prepended lines
	// adjust scroll offset when scrolled down.
	lastTop uint64
	// rowH is the last measured single-line row height for scroll anchoring.
	rowH float32
}

func (o *logListView) scrollState() *ui.ScrollState {
	if o.scroll == nil {
		o.scroll = ui.NewScrollState()
	}
	return o.scroll
}

// logAtTop is how far from the top (DIPs) the list still shows it.
const logAtTop = 1

// logsFollow keeps the list at its top when it showed its top in the last
// frame as new lines come, and keeps the viewport anchored when scrolled down.
func (a *app) logsFollow(o *logListView, lines []core.LogEntry) {
	st := o.scrollState()
	if len(lines) == 0 {
		return
	}
	rowH := o.rowH
	if rowH <= 0 {
		rowH = px(curTheme(ui.Current()), 16)
	}
	newest := lines[0].Seq
	if st.Y() <= logAtTop {
		if newest > o.seen {
			st.ScrollTo(0, 0)
			o.seen = newest
		}
		o.lastTop = newest
		return
	}
	if o.lastTop > 0 && newest > o.lastTop {
		added := 0
		for _, e := range lines {
			if e.Seq <= o.lastTop {
				break
			}
			added++
		}
		if added > 0 {
			st.ScrollTo(st.X(), st.Y()+float32(added)*rowH)
		}
	}
	o.lastTop = newest
}

// watchLogRows records the stride of the list on screen, not the rows
// of a previous list when building its replacement. TrackScroll publishes
// the scroll position after layout, when the virtual rows have bounds.
func (a *app) watchLogRows(o *logListView) {
	st := o.scrollState()
	ui.Effect(func() {
		if st.Y() <= logAtTop {
			return
		}
		for i := range a.logSel.rows {
			b := a.logSel.rows[i].el.Bounds()
			if b.H <= 0 {
				continue
			}
			o.rowH = b.H
			if i+1 < len(a.logSel.rows) {
				if next := a.logSel.rows[i+1].el.Bounds(); next.H > 0 && next.Y > b.Y {
					o.rowH = next.Y - b.Y
				}
			}
			break
		}
	})
}

// newLines is how many lines came since the list last showed its top.
func newLines(o *logListView, lines []core.LogEntry) int {
	n := 0
	for _, e := range lines {
		if e.Seq <= o.seen {
			break
		}
		n++
	}
	return n
}

// newLinesPill shows, over the top of a list scrolled down, how many lines
// came since it showed its top; a click scrolls back up. Inside the
// list's area, after the list.
func (a *app) newLinesPill(o *logListView, lines []core.LogEntry) {
	c := ui.Current()
	st := o.scrollState()
	a.watchLogRows(o)
	ui.Dynamic(func() {
		if st.Y() <= logAtTop {
			if len(lines) > 0 && lines[0].Seq > o.seen {
				o.seen = lines[0].Seq
			}
			return
		}
		n := newLines(o, lines)
		if n == 0 {
			return
		}
		t := c.Theme()
		k := tok(t)
		label := i18n.N(n, "%d new line", "%d new lines", n)
		// The row spans the list's width to centre the pill, and lets the
		// pointer through to the lines beside it.
		ui.Row().Style(s.Position(s.Absolute), s.Top(px(t, 8)), s.Left(0), s.Right(0), s.Justify(s.Center)).PassThrough(true).Children(func() {
			b := ui.ButtonBase().Key("logs-new-lines").Style(
				s.Padding(px(t, 4), px(t, 10)),
				s.Gap(px(t, 4)),
				s.Align(s.Center),
				s.Radius(px(t, radiusPill)),
				s.Background(k.Ink),
				s.Hover(s.Background(k.InkHover)),
			).Label(label).Tooltip(i18n.T("Show the newest lines"))
			b.Children(func() {
				ui.Icon(icons.AltArrowUp.Linear).Style(s.Width(px(t, 12)), s.Height(px(t, 12)), s.TextColor(k.OnInk))
				ui.Text(label).Style(s.FontSize(px(t, fsMicro)), s.FontWeight(600), s.TextColor(k.OnInk), s.SingleLine(true))
			})
			b.OnClick(func() {
				st.ScrollTo(0, 0)
				o.seen = lines[0].Seq
				a.bump()
			})
		})
	})
}
