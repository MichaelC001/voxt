package main

// Logs: the newest lines of the app and of the helper, as a page (/logs)
// and as a panel under any page, filtered by source and text. (From
// AudioSmith.) Lines are copied and selected as shell_logs_select.go says.

import (
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/deliver"
	"github.com/hehehai/VoxtMini/internal/helper"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/uitext"
	"github.com/hehehai/actnowkit/listsel"
)

// logLines is how many lines the logs view shows at most.
const logLines = 500

func (a *app) logsPage() {
	pageHeader(i18n.T("Logs"), nil)
	a.logsView(false)
}

// logSources are the filters of the logs view: "" every source.
var logSources = []string{"", "app", helper.LogSource}

// visibleLogs are the lines the filters select, the newest first: the
// order the view shows (copies go back to the log's order, copyLogLines).
func (a *app) visibleLogs() []core.LogEntry {
	lines := a.logs.Tail(logLines*4, a.logsSource)
	q := strings.ToLower(strings.TrimSpace(a.logsQuery))
	var out []core.LogEntry
	for _, e := range slices.Backward(lines) {
		if q == "" || strings.Contains(strings.ToLower(e.Message), q) || strings.Contains(strings.ToLower(e.Source), q) {
			out = append(out, e)
			if len(out) == logLines {
				break
			}
		}
	}
	return out
}

// logsView shows the log; panel is the compact form under a page.
func (a *app) logsView(panel bool) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	lines := a.visibleLogs()
	picked := &a.logSel.m
	picked.Prune(logSeqs(lines)) // lines filtered out or gone from the log
	ui.Row().Style(style.Padding(px(t, 6), px(t, sp3), px(t, 6), px(t, sp6)), style.Gap(px(t, 6)), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if panel {
			ui.Text(i18n.T("Logs")).Style(style.FontWeight(600), style.FontSize(px(t, fsCaption)), style.SingleLine(true), style.NoShrink(true))
		}
		var labels []string
		for _, s := range logSources {
			labels = append(labels, uitext.LogSourceLabel(s))
		}
		chosen := ui.NewSignal(uitext.LogSourceLabel(a.logsSource))
		ui.Select(chosen, labels).Key("logs-source").Label(i18n.T("Source")).Style(style.MinWidth(px(t, 110)), style.Shrink(1)).OnChange(func() {
			v := chosen.Peek()
			for _, src := range logSources {
				if uitext.LogSourceLabel(src) == v {
					a.logsSource = src
				}
			}
			a.bump()
		})
		querySig := bindSig(a, &a.logsQuery)
		ui.TextInput(querySig).Placeholder(i18n.T("Filter")).OnChange(func() {
			a.logsQuery = querySig.Peek()
			a.bump()
		}).Key("logs-search").Style(style.Width(px(t, 200)), style.Shrink(1), style.MinWidth(px(t, 80))).Label(i18n.T("Filter the logs"))
		ui.Spacer()
		selRev := a.logSel.selRevSig()
		ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(func() {
			ui.Dynamic(func() {
				_ = selRev.Get()
				ui.Row().Style(style.Gap(px(t, 6)), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					if n := picked.Count(); n > 0 {
						// While lines are selected: how many, Copy and Deselect.
						ui.Text(i18n.N(n, "%d line selected", "%d lines selected", n)).Style(style.FontSize(px(t, fsMicro)), style.FontWeight(600), style.TextColor(k.AccentInk), style.SingleLine(true), style.NoShrink(true))
						quietButton(icons.Copy, i18n.T("Copy")).Key("logs-copy-sel").Tooltip(i18n.N(n, "Copy %d selected line", "Copy %d selected lines", n)).OnClick(func() {
							a.copyLogLines(c, listsel.Items(picked, lines, entrySeq))
						})
						quietButton(icons.Close, i18n.T("Deselect")).Key("logs-deselect").OnClick(func() {
							picked.Clear()
							a.logSel.bumpSel()
						})
					} else {
						ui.Text(i18n.N(len(lines), "%d line", "%d lines", len(lines))).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3), style.SingleLine(true))
						iconButton(icons.Copy, i18n.T("Copy all lines shown")).Key("logs-copy").Disabled(len(lines) == 0).OnClick(func() {
							a.copyLogLines(c, lines)
						})
					}
				})
			})
		})
		if path := a.logs.Path(); path != "" {
			iconButton(icons.FolderOpen, i18n.T("Open log file")).Key("logs-open").OnClick(func() {
				mygo.Shell.OpenPath(path)
			})
		}
		if panel {
			iconButton(icons.Close, i18n.T("Close")).Key("logs-close").OnClick(func() {
				a.logsPanel = false
				a.bump()
			})
		}
	})
	ui.Divider()
	if len(lines) == 0 {
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(i18n.T("No log lines yet.")).Style(style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	a.logRows(lines, viewOf(panel))
}

// logRows are the lines, the newest first, in a list that keeps its place
// as lines come (shell_logs_order.go) and that the pointer selects
// (shell_logs_select.go): the line under it lit, the lines selected in the
// accent's tint.
func (a *app) logRows(lines []core.LogEntry, v logView) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	s := &a.logSel
	o := &s.views[v]
	st := o.scrollState()
	a.logsFollow(o, lines) // before the list: where it goes
	selRev := s.selRevSig()
	s.rows = s.rows[:0]
	ui.Column().Key("logs-area").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		list := ui.List(lines, entrySeq, func(e core.LogEntry, _ ui.ListRow) {
			color := style.Palette.Text
			switch e.Level {
			case core.SeverityError:
				color = style.Palette.Danger
			case core.SeverityWarning:
				color = style.Palette.Warning
			case core.SeverityDebug:
				color = k.Text3
			}
			seq := e.Seq
			row := ui.Row().Style(
				style.Gap(px(t, 8)),
				style.Padding(px(t, 1), px(t, 4)),
				style.Radius(px(t, radiusChip)),
				style.Dynamic(func() style.Attr {
					_ = selRev.Get()
					selected := s.m.IsSelected(seq)
					pressing := s.m.Pressed()
					switch {
					case selected && !pressing:
						return style.Of(style.Background(k.Selected), style.Hover(style.Background(k.SelectedHover)))
					case selected:
						return style.Background(k.Selected)
					case !pressing:
						return style.Hover(style.Background(k.Hover))
					}
					return style.Attr{}
				}),
			)
			s.rows = append(s.rows, logRowRef{seq: e.Seq, el: row})
			a.logRowMenu(row, e, lines)
			row.Children(func() {
				ui.Text(e.Time.Format("15:04:05")).Style(style.Font("monospace"), style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3), style.NoShrink(true))
				ui.Text(e.Source).Style(style.Font("monospace"), style.FontSize(px(t, fsMicro)), style.TextColor(k.Text2), style.Width(px(t, 80)), style.NoShrink(true), style.SingleLine(true), style.Ellipsis("…"))
				// Not Selectable: the pointer chooses lines, not characters.
				ui.Text(e.Message).Style(style.Font("monospace"), style.FontSize(px(t, 11)), style.TextColor(color), style.Grow(1), style.MinWidth(0))
			})
		}).Key("logs-rows")

		// It holds the keyboard without a ring, which a click is not
		// (threads/204-user-1213: a ring along its top). A List scrolls
		// and so clips its rows already (Overflow(Scroll)); Clip in its
		// place would stop it scrolling.
		el := list.TrackScroll(st).Style(style.Grow(1), style.MinHeight(0), style.Padding(px(t, 5), px(t, sp3-4), px(t, 5), px(t, sp6-4))).Focusable().FocusRing(false).Label(i18n.T("Log lines"))
		el.OnPointer(a.logsPointer(c, el, o, lines))
		ui.OnFrame(func(ui.Frame) bool {
			if !s.m.Dragging() {
				return true
			}
			origin := el.Bounds()
			if origin.H <= 0 {
				return true
			}
			s.origin = origin
			seq, ok := s.hit(origin.Y, s.drag.y, true)
			changed := s.m.Move(s.drag.x, s.drag.y, seq, ok, logSeqs(lines))
			before := st.Y()
			scrolled := logsAutoScroll(curTheme(c), s.drag.y, origin.H, st) && st.Y() != before
			if changed || scrolled {
				s.bumpSel()
			}
			return true
		})
		a.logsKeys(c, el, lines)
		a.newLinesPill(o, lines) // over the list's top
	})
}

// mygoClipboard copies text (the history's) through the window's
// clipboard, sanitized as a paste is (internal/deliver's sanitize.go).
func mygoClipboard(text string) {
	ui.Current().WriteClipboard(deliver.Sanitize(text))
}
