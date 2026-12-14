package main

// The History settings dialog's work (history_settings.go), off the main
// thread: the automatic clean-up (settings.History, the store's Prune),
// the recordings folder (where it is, missing at the start, moving it),
// their size, export and deleting them all (internal/recordings).
//
// The clean-up runs at the start, after each change of the history (a
// new entry: historyChanged), when its setting
// changes and once a day (history_retry.go's sweep). Each entry it deletes goes with its recording, kept or kept
// for a while (a failed recognition's); the history's observers hear of
// it.

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/recordings"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// chooseFolder asks for a folder (title, the button's label) and gives
// it to then on the main thread; tests replace it.
var chooseFolder = func(a *app, title, button string, then func(string)) {
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: title,
			Directory: true, CreateDirectories: true, ButtonLabel: button})
		if err != nil || len(dirs) == 0 {
			return
		}
		a.post(func() { then(dirs[0]) })
	}()
}

// retention is what the history keeps under h at now.
func retention(h settings.History, now time.Time) store.Retention {
	return store.Retention{Before: h.Cutoff(now), PerKind: h.PerKind()}
}

// openHistorySettings applies the saved recordings folder and runs the
// clean-up once, as the app starts (newApp).
func (a *app) openHistorySettings() {
	a.applyAudioDir()
	a.pruneHistory()
}

// historySettingsChanged applies a change of settings.History
// (settingsChanged).
func (a *app) historySettingsChanged(old, new settings.Settings) {
	if old.History.AudioDir != new.History.AudioDir {
		a.applyAudioDir()
	}
	if !old.History.SameCleanup(new.History) {
		a.pruneHistory()
	}
}

// pruneHistory runs the clean-up in the background; one at a time, and
// once more when asked while it runs.
func (a *app) pruneHistory() {
	hs := &a.histSet
	if hs.pruning {
		hs.pruneAgain = true
		return
	}
	rt := retention(a.prefs.History, time.Now())
	if rt.Zero() {
		return
	}
	hs.pruning = true
	h := a.lib.store.History()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		n, err := h.Prune(ctx, rt)
		a.post(func() {
			hs := &a.histSet
			hs.pruning = false
			if err != nil {
				log.Printf("history: clean-up: %v", err)
			}
			if n > 0 {
				log.Printf("history: the clean-up deleted %d entries", n)
				a.refreshHistory()
			}
			if hs.pruneAgain {
				hs.pruneAgain = false
				a.pruneHistory()
			}
		})
	})
}

// askCleanup saves a new clean-up setting, after asking when it would
// delete entries now (the dialog's question shows their number).
func (a *app) askCleanup(next settings.History) {
	hs := &a.histSet
	hs.formFor, hs.pruneTo, hs.pruneDone = "asking", &next, false
	rt := retention(next, time.Now())
	h := a.lib.store.History()
	a.async(func() {
		n, err := h.CountPrune(context.Background(), rt)
		a.dispatch(func() {
			if hs.pruneTo != &next {
				return // a newer choice superseded this one
			}
			if hs.pruneDone {
				hs.pruneTo, hs.pruneDone = nil, false
				if err == nil && n == 0 {
					a.saveCleanup(next)
				}
				return // never show a late confirmation, even after reopening
			}
			if !hs.open || hs.formFor != "asking" {
				return
			}
			if err != nil {
				a.toast(i18n.T("Could not read the history: %v", err))
				hs.formFor = "" // the controls show the setting again
			} else if n > 0 {
				hs.pruneAsk, hs.pruneN = true, n
			} else {
				a.saveCleanup(next)
				return
			}
			a.bump()
		})
	})
}

// saveCleanup saves the clean-up's part of h (the folder stays).
func (a *app) saveCleanup(h settings.History) {
	a.histSet.formFor, a.histSet.pruneTo, a.histSet.pruneDone = "", nil, false
	a.updateSettings(func(s *settings.Settings) {
		s.History.CleanupOff, s.History.KeepDays, s.History.KeepCount = h.CleanupOff, h.KeepDays, h.KeepCount
	})
}

// applyAudioDir makes the saved recordings folder the store's, or, when
// it is missing (a drive not connected), the default one until it is
// back: the dialog and the History page say so.
func (a *app) applyAudioDir() {
	hs := &a.histSet
	hs.dirSeq++
	seq := hs.dirSeq
	dir := a.prefs.History.AudioDir
	h := a.lib.store.History()
	a.async(func() {
		use, missing := dir, ""
		if dir != "" {
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				use, missing = "", dir
				log.Printf("history: the recordings folder %s is not available: recording into %s", dir, h.DefaultAudioDir())
			}
		}
		a.dispatch(func() {
			if hs.dirSeq != seq || a.prefs.History.AudioDir != dir {
				return
			}
			h.SetAudioDir(use) // memory only; never undo a newer check or move
			if hs.audioMissing != missing {
				hs.audioMissing, hs.usage = missing, nil
				a.bump()
			}
		})
	})
}

// loadRecordingUsage measures the recordings for the dialog.
func (a *app) loadRecordingUsage() {
	hs := &a.histSet
	u := &recordingUsage{}
	hs.usage = u
	h := a.lib.store.History()
	a.async(func() {
		n, bytes, err := recordings.Usage(context.Background(), h)
		a.dispatch(func() {
			if hs.usage != u || !hs.open {
				return
			}
			if err != nil {
				n, bytes = -1, 0
			}
			u.n, u.bytes, u.done = n, bytes, true
			a.bump()
		})
	})
}

// startWork marks the dialog busy with a cancellable job, and returns its
// context and a progress callback for its goroutine.
func (a *app) startWork(what string) (context.Context, func(done, total int)) {
	ctx, cancel := context.WithCancel(context.Background())
	hs := &a.histSet
	hs.busy, hs.done, hs.total, hs.cancel = what, 0, 0, cancel
	// Move and Export call back serially for every file. Send the first
	// and last counts immediately, sampling the rest at most ten times/s.
	last := -1
	var next time.Time
	return ctx, func(done, total int) {
		now := time.Now()
		if done == last || (done < total && now.Before(next)) || ctx.Err() != nil {
			return
		}
		last, next = done, now.Add(100*time.Millisecond)
		a.dispatch(func() {
			if ctx.Err() != nil { // Cancel or endWork ran while queued.
				return
			}
			hs.done, hs.total = done, total
			if hs.open { // Done can close the dialog while the job runs.
				a.bump()
			}
		})
	}
}

// endWork clears the dialog's job.
func (a *app) endWork() {
	hs := &a.histSet
	if hs.cancel != nil {
		hs.cancel()
	}
	hs.busy, hs.cancel = "", nil
	hs.usage = nil
	a.stReport = nil // Settings → Storage measures again
}

// moveRecordings moves the recordings to dir ("" = the default folder).
func (a *app) moveRecordings(dir string) {
	if a.histSet.busy != "" { // A folder picker can return after another job started.
		return
	}
	h := a.lib.store.History()
	def := h.DefaultAudioDir()
	if dir == "" {
		dir = def
	}
	saved := ""
	if filepath.Clean(dir) != filepath.Clean(def) {
		saved = dir
	}
	from := h.AudioDir()
	st := a.settings
	commit := func() error {
		h.SetAudioDir(saved)
		err := st.Update(context.Background(), func(s *settings.Settings) { s.History.AudioDir = saved })
		if err != nil {
			h.SetAudioDir(from)
		}
		return err
	}
	if filepath.Clean(from) == filepath.Clean(dir) {
		// Nothing to move (back to the default while the other is missing).
		h.SetAudioDir(saved)
		a.updateSettings(func(s *settings.Settings) { s.History.AudioDir = saved })
		return
	}
	if err := recordings.CheckTarget(from, dir); err != nil {
		a.toast(i18n.T("Cannot move the recordings there: %v", err))
		return
	}
	a.histSet.dirSeq++ // the move owns the folder until it commits
	ctx, progress := a.startWork("move")
	a.async(func() {
		res, err := recordings.Move(ctx, h, dir, commit, progress)
		a.post(func() {
			canceled := ctx.Err() != nil
			a.endWork()
			switch {
			case err != nil && canceled:
				a.toast(i18n.T("The recordings were not moved"))
			case err != nil:
				a.toast(i18n.T("The recordings were not moved: %v", err))
			case res.Missing > 0:
				a.toast(i18n.N(res.Moved, "Moved %d recording to %s", "Moved %d recordings to %s", res.Moved, uitext.ShortPath(dir)) + " · " +
					i18n.N(res.Missing, "%d was not found", "%d were not found", res.Missing))
			default:
				a.toast(i18n.N(res.Moved, "Moved %d recording to %s", "Moved %d recordings to %s", res.Moved, uitext.ShortPath(dir)))
			}
		})
	})
}

// exportRecordings exports into dir the recordings of every entry, or of
// those the History page shows (its tab and search).
func (a *app) exportRecordings(dir string, shown bool) {
	if a.histSet.busy != "" {
		return
	}
	h := a.lib.store.History()
	q := store.HistoryQuery{WithAudio: true}
	if shown {
		q.Kind, q.Search = a.hist.kind(), a.histSearch()
	}
	ctx, progress := a.startWork("export")
	a.async(func() {
		list, err := h.List(ctx, q)
		var res recordings.ExportResult
		if err == nil {
			res, err = recordings.Export(ctx, h, list, dir, progress)
		}
		a.post(func() {
			canceled := ctx.Err() != nil
			a.endWork()
			msg := i18n.N(res.Exported, "Exported %d recording", "Exported %d recordings", res.Exported)
			switch {
			case err != nil && !canceled:
				a.toast(i18n.T("Could not export the recordings: %v", err))
				return
			case canceled:
				msg = i18n.T("Export stopped") + " · " + msg
			}
			if res.Skipped > 0 {
				msg += " · " + i18n.N(res.Skipped, "%d was not found", "%d were not found", res.Skipped)
			}
			if res.Failed > 0 {
				msg += " · " + i18n.N(res.Failed, "%d could not be copied", "%d could not be copied", res.Failed)
			}
			a.toast(msg)
		})
	})
}

// deleteRecordings deletes every recording; the entries stay.
func (a *app) deleteRecordings() {
	h := a.lib.store.History()
	a.async(func() {
		n, err := h.DeleteAudio(context.Background())
		a.post(func() {
			a.histSet.usage = nil
			a.stReport = nil
			if err != nil {
				a.toast(i18n.T("Could not delete the recordings: %v", err))
			} else {
				a.toast(i18n.N(n, "Deleted %d recording", "Deleted %d recordings", n))
			}
			if n > 0 {
				a.historyChanged()
			}
		})
	})
}
