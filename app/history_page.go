package main

// The History page (/history): finished sessions by feature
// (Transcribe, Translate, Rewrite), newest first, searchable (the store's
// full-text index), and the details of one in a side panel beside the
// list, or over it when the window is narrow: its texts to copy, where it
// went, the models, the time of each stage, why it failed,
// its recording in Finder, and Delete. An entry's context menu has the
// same (history_menu.go).
//
// The History settings dialog (history_settings.go) holds what the
// history keeps: its recordings and the automatic clean-up.
//
// The page reads its tab and search in the background, a page at a time
// as the user scrolls (history_paging.go).

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// historyLimit is how many entries the list holds at most: the newest.
const historyLimit = 500

// Widths of the details panel and of the list beside it (DIPs at 100 %):
// under both, the panel shows over the list. Both fit beside the sidebar
// in the default window (800 wide: a 600-wide page) and beside the rail in
// the smallest (680).
const (
	historyPanelW   = 290
	historyListMinW = 300
)

// historyState is the History page's view state.
type historyState struct {
	hist    historyView
	histSet histSettingsState // history_settings.go
}

// historyView is the History page's state.
type historyView struct {
	tab    int    // the kind shown: an index in store.Kinds
	query  string // the search field
	list   []store.Entry
	filter store.HistoryQuery // kind and search of list, without paging
	next   string             // ID expected at the next offset; empty at the end
	cancel func()             // pending search timer or store read
	read   bool               // the first read has finished
	seq    int                // only the latest read lands
	stale  bool               // an entry changed while the page was not shown
	err    string             // the last read's error
	sel    string             // the entry in the details panel
	anchor *store.Entry       // its snapshot while we page to it in a new list
	keyRow string             // keyboard target for the history list
	// The Delete dialog: open, and the entry it deletes.
	delAsk bool
	delID  string
	retry  entryRetry  // the entry made again from its recording (history_retry.go)
	play   recPlayback // the recording that plays (history_playback.go)
	ask    followUps   // the follow-up questions shown (history_followup.go)
}

// revealInFinder shows a file in Finder; tests replace it.
var revealInFinder = func(path string) { mygo.Shell.ShowItemInFolder(path) }

// historyKind is the kind of the tab shown.
func (h *historyView) kind() store.Kind {
	return store.Kinds[min(max(h.tab, 0), len(store.Kinds)-1)]
}

// selected is the entry in the details panel, nil for none.
func (h *historyView) selected() *store.Entry {
	if h.anchor != nil && h.anchor.ID == h.sel {
		return h.anchor
	}
	return h.entry(h.sel)
}

func (h *historyView) entry(id string) *store.Entry {
	if id == "" {
		return nil
	}
	for i := range h.list {
		if h.list[i].ID == id {
			return &h.list[i]
		}
	}
	return nil
}

// historyChanged notifies the views and runs retention. Retention itself
// only notifies the views, so a deletion doesn't trigger another sweep.
func (a *app) historyChanged() {
	a.refreshHistory()
	a.pruneHistory()
}

func (a *app) refreshHistory() {
	if a.win == nil && a.uiCtx == nil {
		return // startup clean-up before the window or menu exists
	}
	a.histSet.usage = nil // a session or clean-up may have changed the recordings
	for _, fn := range a.onHistory {
		fn()
	}
}

// historyShown refreshes the list on navigation or a history change.
func (a *app) historyShown() {
	if a.historyVisible() {
		a.loadHistory()
		return
	}
	a.hist.stopRead()
	a.hist.stale = true
}

// historyPage builds the page.
func (a *app) historyPage() {
	c := ui.Current()
	t := curTheme(c)
	h := &a.hist
	ui.OnCleanup(func() {
		// Also runs on ordinary rebuilds: cancel only on leaving the page.
		if h.cancel != nil && !a.historyVisible() {
			h.stopRead()
			h.stale = true
		}
	})
	// A read that pageShown did not start: the first, or after a change.
	if h.cancel == nil && (!h.read || h.stale) && a.historyVisible() {
		a.loadHistory()
	}
	pageHeader(i18n.T("History"), func() {
		if n := len(h.list); n > 0 {
			label := i18n.N(n, "%d entry", "%d entries", n)
			if h.next != "" || n >= historyLimit {
				label = i18n.T("Newest %d", n)
			}
			caption(label).Style(s.SingleLine(true))
		}
		a.historySettingsButton() // history_settings.go: a setting of the page, not a filter
	})
	ui.Row().Style(s.Padding(px(t, sp1), px(t, sp6), px(t, sp3)), s.Gap(px(t, sp2)), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		tabs := []string{i18n.T("Transcribe"), i18n.T("Translate"), i18n.T("Rewrite")}
		tabSig := bindSig(a, &h.tab)
		ui.Segmented(tabSig, tabs...).Key("hist-tab").Label(i18n.T("Feature")).Style(s.NoShrink(true)).OnChange(func() {
			h.tab = tabSig.Peek()
			h.sel = ""
			a.loadHistory()
			a.bump()
		})
		qSig := bindSig(a, &h.query)
		searchField("hist-search", qSig, i18n.T("Search"), px(t, 360)).OnChange(func() {
			h.query = qSig.Peek()
			a.searchHistory()
		}).Label(i18n.T("Search the history"))
	})
	a.historyFolderNotice()
	if !a.prefs.Privacy.KeepHistory {
		ui.Column().Style(s.Padding(0, px(t, sp6), px(t, sp3)), s.NoShrink(true)).Children(func() {
			notice("hist-off", noticeInfo, i18n.T("History is off: new results are not kept."), "", func() {
				ghostButton(i18n.T("Privacy settings")).Key("hist-off-priv").OnClick(func() {
					a.navigate("/settings/privacy")
				})
			}, nil)
		})
	}
	if h.err != "" {
		ui.Column().Style(s.Padding(0, px(t, sp6), px(t, sp3)), s.NoShrink(true)).Children(func() {
			notice("hist-err", noticeError, i18n.T("Could not read the history."), h.err, func() {
				a.reportLink(failure{key: "history", title: i18n.T("Could not read the history."), code: codeHistory,
					kind: kindHistoryRead, where: "History", message: h.err})
				ghostButton(i18n.T("Try again")).Key("hist-err-retry").OnClick(func() {
					a.loadHistory()
				})
			}, nil)
		})
	}
	list, sel := h.list, h.selected()
	w := px(t, historyPanelW)
	inline := a.pageFits(w + px(t, historyListMinW))
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
		body := ui.Column().Style(s.Grow(1), s.MinWidth(0))
		if h.read { // fade the new results, not the wait for a slow read
			body.Style(a.fades.pageTab.show(itoa(h.tab)))
		}
		body.Children(func() {
			switch {
			case !h.read:
				// The first read is on its way: no empty state yet.
			case len(list) == 0:
				a.historyEmpty()
			default:
				a.historyList()
			}
		})
		if h.play.id != "" && (sel == nil || sel.ID != h.play.id || sel.Audio == "") {
			a.stopRecording() // the recording can go even if its entry stays
		}
		if h.ask.id != "" && (sel == nil || sel.ID != h.ask.id) {
			a.resetFollowUps()
		}
		if sel != nil {
			closePanel := func() {
				if !h.delAsk { // a click in the Delete dialog is outside the drawer
					h.sel = ""
				}
			}
			a.sidePanel("hist-detail", w, inline, false, i18n.T("Entry details"), a.scrollOf("page/hist-detail/"+sel.ID), closePanel, func() {
				a.historyDetail(*sel)
			})
		}
	})
	a.historyDeleteDialog()
	a.historySettingsDialog()
}

// historyEmpty is the list's empty state: nothing kept yet for the tab,
// or nothing matching the search.
func (a *app) historyEmpty() {
	h := &a.hist
	if q := strings.TrimSpace(h.query); q != "" {
		if r := []rune(q); len(r) > 40 {
			q = string(r[:40]) + "…"
		}
		emptyState(icons.Magnifer, i18n.T("Nothing matches “%s”", q),
			i18n.T("The search looks in what was said, selected and written."), func() {
				ghostButton(i18n.T("Clear the search")).OnClick(func() {
					h.query = ""
					a.loadHistory()
				})
			})
		return
	}
	switch h.kind() {
	case store.KindTranslate:
		emptyState(translateIcon, i18n.T("No translations yet"),
			i18n.T("Each translation shows up here with its source."), func() {
				ghostButton(i18n.T("Set up Translate")).OnClick(func() {
					a.navigate("/translate")
				})
			})
	case store.KindRewrite:
		emptyState(rewriteIcon, i18n.T("No rewrites yet"),
			i18n.T("Each answer shows up here with your instruction."), func() {
				ghostButton(i18n.T("Set up Rewrite")).OnClick(func() {
					a.navigate("/rewrite")
				})
			})
	default:
		emptyState(icons.History, i18n.T("No transcriptions yet"),
			i18n.T("Each result shows up here, to find and copy again."), func() {
				ghostButton(i18n.T("Set up Transcribe")).OnClick(func() {
					a.navigate("/transcribe")
				})
			})
	}
}

// historyRow is an entry in the list: the first line of its result (why
// it failed, when it did), its marks, and when, in which app and how long
// it was spoken. A click shows its details, or hides them; its context
// menu copies, shows or deletes it.
func (a *app) historyRow(e store.Entry) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	h := &a.hist
	title, failed := uitext.EntryTitle(e)
	row := ui.ButtonBase().Key("hist-row-"+e.ID).Style(
		s.Padding(px(t, sp2), px(t, sp2)),
		s.Margin(0, px(t, sp4)),
		s.Radius(px(t, radiusControl)),
		s.Gap(px(t, sp2)),
		s.Align(s.Start),
		s.Hover(s.Background(k.Hover)),
	).Label(title)
	if h.sel == e.ID {
		row.Style(s.Background(k.Pressed))
	}
	row.OnClick(func() {
		// The keys act on the row clicked last (entryKeys): the list
		// takes the keyboard as a click in it does on the Mac, the row
		// itself without Full Keyboard Access. The row does not take it
		// itself (Focus): that showed a focus ring and scrolled it into
		// view, over the row under it (threads/204-user-1213).
		h.keyRow = e.ID
		if h.sel == e.ID {
			h.sel = ""
		} else {
			h.sel = e.ID
		}
		a.bump()
	})
	a.entryMenu(row, e, true, func() { h.sel = e.ID; a.bump() }) // history_menu.go
	row.Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(px(t, 3))).Children(func() {
			ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center)).Children(func() {
				tx := ui.Text(title).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1))
				if failed {
					tx.Style(s.TextColor(k.Text2))
				}
				a.entryStatus(e) // history_retry.go
			})
			// The times are relative: minuteRev (live.go).
			ui.Text(func() string { _ = a.minuteRev.Get(); return uitext.EntryMeta(e) }).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text3), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		})
	})
}

// entryMarks are an entry's status marks: failed or cancelled, or left
// in the answer card, or copied from it.
func entryMarks(e store.Entry) {
	c := ui.Current()
	k := tok(curTheme(c))
	switch e.Status {
	case store.StatusFailed:
		tagChip(i18n.T("Failed")).Style(s.TextColor(k.Danger)).Tooltip(i18n.T("No recording was kept, so it cannot be retried"))
		return
	case store.StatusCancelled:
		tagChip(i18n.T("Cancelled"))
		return
	}
	switch e.Delivery {
	case "card":
		tagChip(i18n.T("Not inserted")).Tooltip(i18n.T("Shown in the answer card, and not inserted"))
	case "copy":
		tagChip(i18n.T("Copied")).Tooltip(i18n.T("Copied from the answer card"))
	}
}
