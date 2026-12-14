package main

// The context menu of a history entry, on History's rows and Home's recent
// results: Copy (its result), Copy the recognised text, Show details, Show
// the recording in Finder, and Delete (confirmed by historyDeleteDialog).
// On History a focused row takes ⌘C and ⌫ too. Auralink has the same
// menu without the recognised text and the recording.

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/store"
)

// entryCopyText is what Copy puts on the clipboard: the entry's result (as
// the details' "Copy the result" and Home's copy button), else, for an
// entry that failed after recognition, the recognised text; "" for none.
func entryCopyText(e store.Entry) string {
	if s := strings.TrimSpace(e.Result); s != "" {
		return s
	}
	return strings.TrimSpace(e.RawText)
}

// entryRawCopy is the recognised text the menu offers apart: "" when
// there is none or Copy copies it already.
func entryRawCopy(e store.Entry) string {
	if raw := strings.TrimSpace(e.RawText); raw != entryCopyText(e) {
		return raw
	}
	return ""
}

// entryMenu gives row an entry's context menu; details shows the entry's
// details, as a click on the row does. keys adds ⌘C and ⌫ while the row
// has the focus, and shows them by the items. The menu's function runs in
// build passes (as it opens, and in the frame after an item was chosen):
// it reaches the store only through the Delete dialog.
func (a *app) entryMenu(row ui.Element, e store.Entry, keys bool, details func()) {
	text, raw := entryCopyText(e), entryRawCopy(e)
	row.ContextMenu(func(m *ui.Menu) {
		m.Style(a.popupMotion())
		cp := m.Item(i18n.T("Copy")).Disabled(text == "")
		if keys {
			cp.Shortcut(ui.Cmd, ui.KeyC)
		}
		cp.OnClick(func() {
			a.copyEntry(text)
		})
		if raw != "" {
			m.Item(i18n.T("Copy the recognised text")).OnClick(func() {
				a.copyEntry(raw)
			})
		}
		m.Item(i18n.T("Show details")).OnClick(func() {
			details()
		})
		if e.Audio != "" {
			m.Item(i18n.T("Show the recording in Finder")).OnClick(func() {
				revealInFinder(filepath.Join(a.lib.store.History().AudioDir(), e.Audio))
			})
			m.Item(retryLabel(e)).Disabled(a.hist.retry.id != "").OnClick(func() {
				a.retryEntry(e) // history_retry.go
			})
		}
		m.Separator()
		del := m.Item(i18n.T("Delete"))
		if keys {
			del.Shortcut(0, ui.KeyBackspace)
		}
		del.OnClick(func() {
			a.askDeleteEntry(e.ID)
		})
	})
	if keys {
		a.entryKeys(row, func() *store.Entry { return &e })
	}
}

// A focused row and the list itself (the last row clicked) take the same
// shortcuts. On macOS the Edit menu can send Copy as a command instead.
func (a *app) entryKeys(target ui.Element, entry func() *store.Entry) {
	copyText := func() bool {
		if e := entry(); e != nil {
			if text := entryCopyText(*e); text != "" {
				a.copyEntry(text)
				return true
			}
		}
		return false
	}
	target.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputCommand && ev.Text == "copy" {
			copyText()
		}
	})
	target.OnKey(func(k ui.KeyEvent) bool {
		switch {
		case k.Mods == ui.Cmd && k.Key == ui.KeyC:
			return copyText()
		case k.Mods == 0 && (k.Key == ui.KeyBackspace || k.Key == ui.KeyDelete):
			if e := entry(); e != nil {
				a.askDeleteEntry(e.ID)
				return true
			}
		}
		return false
	})
}

// copyEntry copies an entry's text, as the details' copy buttons do.
func (a *app) copyEntry(text string) {
	mygoClipboard(text)
	a.toast(i18n.T("Copied"))
}

// askDeleteEntry opens the Delete dialog (historyDeleteDialog, on History
// and Home) for an entry.
func (a *app) askDeleteEntry(id string) {
	a.hist.delAsk, a.hist.delID = true, id
	a.bump()
}
