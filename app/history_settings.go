package main

// The History page's History settings dialog (Voxt's
// HistoryAudioSettingsSheet): the recordings (keeping them, as Settings →
// Privacy; their folder, moved with them; their size; exporting them;
// deleting them all) and the automatic clean-up (on, keeping 90 days and
// any number of entries by default, as Voxt). A clean-up setting that
// would delete entries now asks first, with their number. The work is in
// history_settings_ops.go.

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// histSettingsState is the dialog's state.
type histSettingsState struct {
	open bool
	// The clean-up's controls, and the setting and language they show
	// (formFor; "" = read them again, "asking" = a choice waits for its
	// count or its question).
	cleanOn           bool
	daysSel, countSel string
	formFor           string
	exportSel         string
	// The question before a clean-up setting deletes entries: open, how
	// many, the setting.
	pruneAsk  bool
	pruneN    int
	pruneTo   *settings.History
	pruneDone bool // Done while counting: save only if nothing would be deleted
	// The question before deleting every recording.
	delAudioAsk bool
	usage       *recordingUsage // nil to measure again
	// audioMissing is the folder chosen for the recordings when it was
	// not there (the default one is in use meanwhile).
	audioMissing string
	dirSeq       int // only the latest folder check can switch the store
	// busy is the job running ("move", "export"), with its progress.
	busy        string
	done, total int
	cancel      context.CancelFunc
	// The clean-up runs; it runs again when it ends.
	pruning, pruneAgain bool
}

type recordingUsage struct {
	n     int // -1 on failure
	bytes int64
	done  bool
}

// keepDaysLabels and keepCountLabels are the choices' labels, in
// settings.KeepDaysChoices' and KeepCountChoices' order.
func keepDaysLabels() []string {
	return []string{i18n.T("1 year"), i18n.T("6 months"), i18n.T("3 months"), i18n.T("30 days"), i18n.T("1 week")}
}

func keepCountLabels() []string {
	out := []string{i18n.T("No limit")}
	for _, n := range settings.KeepCountChoices[1:] {
		out = append(out, strconv.Itoa(n))
	}
	return out
}

// histSearch is the History page's search.
func (a *app) histSearch() string { return strings.TrimSpace(a.hist.query) }

// historySettingsButton is the History page's button that opens the
// dialog, right of its search field.
func (a *app) historySettingsButton() {
	iconButton(icons.Tuning2, i18n.T("History settings")).Style(style.NoShrink(true)).OnClick(func() {
		a.openHistorySettingsDialog()
	})
}

// openHistorySettingsDialog opens the dialog, measuring the recordings
// and looking for a missing folder again.
func (a *app) openHistorySettingsDialog() {
	hs := &a.histSet
	hs.open, hs.formFor, hs.usage = true, "", nil
	if hs.busy == "" && a.prefs.History.AudioDir != "" {
		a.applyAudioDir()
	}
	a.bump()
}

// syncHistForm sets the clean-up's controls from the setting, unless a
// choice is on its way to it.
func (a *app) syncHistForm() {
	hs := &a.histSet
	h := a.prefs.History
	key := strconv.FormatBool(h.CleanupOff) + "/" + strconv.Itoa(h.Days()) + "/" + strconv.Itoa(h.Count()) + "/" + i18n.Locale()
	if hs.formFor == key || hs.formFor == "asking" {
		return
	}
	hs.formFor, hs.cleanOn = key, !h.CleanupOff
	hs.daysSel = keepDaysLabels()[max(slices.Index(settings.KeepDaysChoices, h.Days()), 0)]
	hs.countSel = keepCountLabels()[max(slices.Index(settings.KeepCountChoices, h.Count()), 0)]
	a.syncSignals()
}

// historySettingsDialog is the dialog, and its questions over it.
func (a *app) historySettingsDialog() {
	hs := &a.histSet
	if !hs.open {
		return
	}
	if hs.usage == nil {
		a.loadRecordingUsage()
	}
	a.syncHistForm()
	openSig := bindSig(a, &hs.open)
	ui.Effect(func() {
		if !openSig.Get() && hs.open { // Escape, backdrop or ×, not Done
			hs.open = false
			a.bump()
		}
	})
	a.dialogFrame("hist-set", openSig, i18n.T("History settings"), "", 560, func() {
		a.histRecordingsSection()
		a.histCleanupSection()
	}, func() {
		ui.Spacer()
		dismiss := a.dismissDialog(&hs.open)
		primaryButton(i18n.T("Done")).Key("hist-set-done").OnClick(func() {
			if hs.formFor == "asking" && !hs.pruneAsk {
				hs.pruneDone = true
			}
			dismiss()
		})
	})
	a.histSetQuestions()
}

// histRecordingsSection is the dialog's Recordings section.
func (a *app) histRecordingsSection() {
	c := ui.Current()
	t := curTheme(c)
	hs := &a.histSet
	h := a.lib.store.History()
	busy := hs.busy != ""
	sectionTitleText(i18n.T("Recordings"))
	a.keepAudioRow("hist-set-audio")
	chosen := a.prefs.History.AudioDir
	shown := chosen
	if shown == "" {
		shown = h.DefaultAudioDir()
	}
	move := i18n.T("Choosing another folder moves the recordings there.")
	settingRowNoteTip("hist-set-dir", i18n.T("Storage location"), move, uitext.ShortPath(shown), func() {
		ui.Button(i18n.T("Choose")).Key("hist-set-choose").Disabled(busy).OnClick(func() {
			chooseFolder(a, i18n.T("Move the recordings"), i18n.T("Move here"), a.moveRecordings)
		})
		iconButton(icons.FolderOpen, i18n.T("Show in Finder")).Key("hist-set-finder").OnClick(func() {
			revealInFinder(h.AudioDir())
		})
		if chosen != "" {
			ui.Button(i18n.T("Use the default")).Key("hist-set-default").Disabled(busy).OnClick(func() {
				a.moveRecordings("")
			})
		}
	})
	if m := hs.audioMissing; m != "" {
		notice("hist-set-missing", noticeWarn, i18n.T("%s is not available: new recordings go to %s until it is back.", uitext.ShortPath(m), uitext.ShortPath(h.DefaultAudioDir())), "", nil, nil)
	}
	u := hs.usage
	usage := i18n.T("Measuring…")
	switch {
	case !u.done:
	case u.n < 0:
		usage = i18n.T("Could not measure them")
	default:
		usage = i18n.N(u.n, "%d recording · %s", "%d recordings · %s", u.n, uitext.HumanBytes(u.bytes))
	}
	settingRowNote("hist-set-usage", i18n.T("Saved recordings"), usage, func() {
		ui.Button(i18n.T("Delete all")).Key("hist-set-delete").Disabled(busy || u.n <= 0).OnClick(func() {
			hs.delAudioAsk = true
			a.bump()
		})
	})
	settingRow("hist-set-export", i18n.T("Export recordings"), "", func() {
		opts := []string{i18n.T("All recordings"), a.shownLabel()}
		if !slices.Contains(opts, hs.exportSel) {
			hs.exportSel = opts[0]
		}
		expSig := bindSig(a, &hs.exportSel)
		ui.Select(expSig, opts).Key("hist-set-scope").Label(i18n.T("Which recordings")).Style(style.Width(px(t, 200)), style.Shrink(1), style.MinWidth(px(t, 120))).OnChange(func() {
			hs.exportSel = expSig.Peek()
		})
		ui.Button(i18n.T("Export")).Key("hist-set-export").Disabled(busy || u.n == 0).OnClick(func() {
			only := hs.exportSel == opts[1]
			chooseFolder(a, i18n.T("Export the recordings"), i18n.T("Export here"), func(dir string) { a.exportRecordings(dir, only) })
		})
	})
	if busy {
		a.histWorkRow()
	}
}

// shownLabel names the recordings the History page shows: its tab, and
// its search.
func (a *app) shownLabel() string {
	tab := []string{i18n.T("Transcribe"), i18n.T("Translate"), i18n.T("Rewrite")}[min(max(a.hist.tab, 0), 2)]
	q := a.histSearch()
	if q == "" {
		return i18n.T("%s only", tab)
	}
	if r := []rune(q); len(r) > 16 {
		q = string(r[:16]) + "…"
	}
	return i18n.T("%s matching “%s”", tab, q)
}

// histWorkRow is the job's progress and its Cancel.
func (a *app) histWorkRow() {
	c := ui.Current()
	t := curTheme(c)
	hs := &a.histSet
	ui.Row().Key("hist-set-busy").Style(style.Gap(px(t, sp3)), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 6))).Children(func() {
			label := i18n.T("Exporting the recordings… %d of %d", hs.done, hs.total)
			if hs.busy == "move" {
				label = i18n.T("Moving the recordings… %d of %d", hs.done, hs.total)
			}
			caption(label)
			frac := 0.0
			if hs.total > 0 {
				frac = float64(hs.done) / float64(hs.total)
			}
			ui.ProgressBar(frac)
		})
		ui.Button(i18n.T("Cancel")).Key("hist-set-cancel").Disabled(hs.cancel == nil).OnClick(func() {
			if hs.cancel != nil {
				hs.cancel()
			}
		})
	})
}

// histCleanupSection is the dialog's Auto-cleanup section.
func (a *app) histCleanupSection() {
	c := ui.Current()
	t := curTheme(c)
	hs := &a.histSet
	sectionTitleText(i18n.T("Auto-cleanup")).Style(style.Margin(px(t, sp4), 0, 0, 0))
	settingRow("hist-set-clean", i18n.T("Clean up automatically"), i18n.T("Deletes old entries and their recordings."), func() {
		sig := bindSig(a, &hs.cleanOn)
		ui.Switch(sig, "").Key("hist-set-clean").Label(i18n.T("Clean up the history")).OnChange(func() {
			hs.cleanOn = sig.Peek()
			next := a.prefs.History
			next.CleanupOff = !hs.cleanOn
			if hs.cleanOn {
				a.askCleanup(next)
			} else {
				a.saveCleanup(next)
			}
		})
	})
	if !hs.cleanOn {
		caption(i18n.T("Entries stay until you delete them."))
		return
	}
	settingRow("hist-set-days", i18n.T("Keep entries for"), "", func() {
		opts := keepDaysLabels()
		sig := bindSig(a, &hs.daysSel)
		ui.Select(sig, opts).Key("hist-set-days").Label(i18n.T("Keep entries for")).Style(style.Width(px(t, 160))).OnChange(func() {
			hs.daysSel = sig.Peek()
			next := a.prefs.History
			next.KeepDays = settings.KeepDaysChoices[max(slices.Index(opts, hs.daysSel), 0)]
			a.askCleanup(next)
		})
	})
	settingRow("hist-set-count", i18n.T("Keep at most"), i18n.T("For each feature."), func() {
		opts := keepCountLabels()
		sig := bindSig(a, &hs.countSel)
		ui.Select(sig, opts).Key("hist-set-count").Label(i18n.T("Keep at most")).Style(style.Width(px(t, 160))).OnChange(func() {
			hs.countSel = sig.Peek()
			next := a.prefs.History
			next.KeepCount = settings.KeepCountChoices[max(slices.Index(opts, hs.countSel), 0)]
			a.askCleanup(next)
		})
	})
}

// histSetQuestions are the dialog's confirmations: a clean-up that
// deletes entries now, deleting every recording.
func (a *app) histSetQuestions() {
	c := ui.Current()
	t := curTheme(c)
	hs := &a.histSet
	if hs.pruneAsk {
		n := hs.pruneN
		pruneSig := bindSig(a, &hs.pruneAsk)
		ui.Effect(func() {
			if !pruneSig.Get() && hs.formFor == "asking" {
				hs.formFor = "" // not saved: the controls show the setting again
				a.bump()
			}
		})
		a.modal("hist-prune", pruneSig, func() {
			ui.Text(i18n.N(n, "Delete %d entry now?", "Delete %d entries now?", n)).Style(style.FontWeight(style.Bold))
			ui.Text(i18n.N(n, "This will delete %d entry and its recording now, and others as they pass the limit. This cannot be undone.",
				"This will delete %d entries and their recordings now, and others as they pass the limit. This cannot be undone.", n)).Style(style.Width(px(t, 380)))
			ui.Row().Style(style.Gap(px(t, sp2)), style.Justify(style.End)).Children(func() {
				ui.Button(i18n.T("Cancel")).Key("hist-prune-cancel").AutoFocus().OnClick(func() {
					hs.pruneAsk = false
					hs.formFor = ""
					pruneSig.Set(false)
					a.bump()
				})
				recordButton(i18n.T("Delete")).Key("hist-prune-ok").OnClick(func() {
					hs.pruneAsk = false
					pruneSig.Set(false)
					a.saveCleanup(*hs.pruneTo)
				})
			})
		})
	}
	if hs.delAudioAsk {
		delSig := bindSig(a, &hs.delAudioAsk)
		a.modal("hist-del-audio", delSig, func() {
			ui.Text(i18n.T("Delete every recording?")).Style(style.FontWeight(style.Bold))
			ui.Text(i18n.T("The recordings of every entry are deleted; the entries and their texts stay. This cannot be undone.")).Style(style.Width(px(t, 380)))
			ui.Row().Style(style.Gap(px(t, sp2)), style.Justify(style.End)).Children(func() {
				ui.Button(i18n.T("Cancel")).Key("hist-delaudio-cancel").AutoFocus().OnClick(a.dismissDialog(&hs.delAudioAsk))
				recordButton(i18n.T("Delete the recordings")).Key("hist-delaudio-ok").OnClick(func() {
					hs.delAudioAsk = false
					delSig.Set(false)
					a.deleteRecordings()
				})
			})
		})
	}
}

// historyFolderNotice is the History page's notice of a recordings
// folder that is missing.
func (a *app) historyFolderNotice() {
	c := ui.Current()
	m := a.histSet.audioMissing
	if m == "" {
		return
	}
	t := curTheme(c)
	ui.Column().Style(style.Padding(0, px(t, sp6), px(t, sp3)), style.NoShrink(true)).Children(func() {
		notice("hist-missing", noticeWarn, i18n.T("%s is not available: new recordings go to %s until it is back.", uitext.ShortPath(m), uitext.ShortPath(a.lib.store.History().DefaultAudioDir())), "", func() {
			ghostButton(i18n.T("History settings")).Key("hist-missing-set").OnClick(func() {
				a.openHistorySettingsDialog()
			})
		}, nil)
	})
}

// showHistorySettings goes to the History page and opens the dialog
// (Settings → Privacy and Storage link to it).
func (a *app) showHistorySettings() {
	a.navigate("/history")
	a.openHistorySettingsDialog()
}
