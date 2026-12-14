package main

// A local model's card on the Models page (models_view.go), with what
// the ActNow family says of it (family spec §7.10.2–§7.10.4): the
// other apps that share it, another app downloading it, the app that
// deleted it for all apps; and the models of other family apps VoxtMini
// can run (models.Model.Borrowed), shown once they are on this Mac.

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/actnow"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/uitext"
	"github.com/hehehai/actnowkit/hfhub"
	fammodels "github.com/hehehai/actnowkit/models"
)

// modelCard is one model, about three short lines: its name with its
// chips and marks (shared with other apps, loaded: an icon with a
// tooltip), what it is good at (one line, all of it in the tooltip), and
// its series and size. The one button is what its state needs
// (Download, Cancel, Use it); the rest is in ⋯ and the context menu.
// Dimmed while hidden.
func (a *app) modelCard(id string) {
	m, _ := models.Lookup(id)
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	st := a.modelStatus[m.ID]
	hidden := a.prefs.Models.IsHidden(m.ID)
	name := uitext.ModelName(m.ID)
	ic := icons.Soundwave
	if m.Kind == models.LLM {
		ic = icons.ChatRoundLine
	}
	el := card().Key("model-card-" + m.ID)
	if hidden {
		el.Style(s.Opacity(0.6))
	}
	menu := func(mn *ui.Menu) { a.modelMenu(mn, m, st) }
	el.ContextMenu(a.popupMenu(menu))
	el.Children(func() {
		ui.Row().Style(s.Gap(px(t, sp3)), s.Align(s.Start)).Children(func() {
			ui.Icon(ic.Linear).Style(s.Width(px(t, 20)), s.Height(px(t, 20)), s.TextColor(k.Text2), s.NoShrink(true), s.Margin(px(t, 1), 0, 0, 0))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(px(t, 2))).Children(func() {
				// The name, its marks, then its chips (they wrap under it in a
				// narrow window rather than cut the name).
				ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(name).Style(s.FontWeight(600))
					if fam := modelFamilyText(m, st); fam != "" && !modelFamilyBusy(st) {
						mark := icons.UsersGroupRounded
						if !st.Downloading && !st.OnDisk && st.DeletedBy != "" {
							mark = icons.TrashBinMinimalistic
						}
						iconMark(mark, k.Text2, fam)
					}
					if _, ok := a.modelMem[m.ID]; ok && st.Installed { // models_memory.go
						text := func() string { _ = a.liveRev.Get(); return modelMemText(a.modelMem[m.ID]) }
						ui.Box().Key("loaded").Style(s.Width(px(t, 16)), s.Height(px(t, 16)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Label(text).Tooltip(text).Children(func() {
							statusDot(k.Accent)
						})
					}
					modelChips(m, st, hidden)
				})
				truncText(uitext.ModelAbout(m.ID))
				// A download's progress follows liveRev (live.go).
				truncText(func() string { _ = a.liveRev.Get(); return modelSeriesText(m, a.modelStatusOf(m.ID, st), name) }).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text2))
			})
			ui.Row().Key("actions").Style(s.Gap(px(t, sp2)), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				a.modelActions(m, st, name)
				a.moreMenu(i18n.T("More actions for %s", name), menu).Key("more")
			})
		})
		if st.Downloading {
			ui.ProgressBar(a.downloadFraction(m.ID, st)).Label(i18n.T("Downloading %s", name))
		}
		if st.Err != nil && !st.Downloading {
			msg, more := uitext.DownloadErrorText(st.Err)
			notice("model-err", noticeError, msg, more, func() {
				a.reportLink(failure{key: m.ID, title: i18n.T("The download failed"), code: codeModel, kind: kindModelDownload,
					where: "Models › Model card", message: st.Err.Error()})
				ui.Button(i18n.T("Try again")).Key("retry").OnClick(func() {
					a.downloadModel(m.ID)
				})
			}, nil)
		}
	})
}

// modelSeriesText is the card's caption: the model's series when its
// name is a plain one ("Qwen3.5 4B OptiQ · 4-bit"), then its size or
// its download's state.
func modelSeriesText(m models.Model, st models.Status, name string) string {
	var size string
	if modelFamilyBusy(st) { // "Downloading in AudioSmith… 43%" says it all
		size = modelFamilyText(m, st)
	} else {
		size = modelSizeText(m, st)
	}
	if name == m.Title {
		return size
	}
	return m.Title + " · " + size
}

// modelFamilyBusy: another app downloads the model, which the caption
// says instead of the size.
func modelFamilyBusy(st models.Status) bool {
	return st.Downloading && st.WaitingFor != "" || !st.Downloading && !st.OnDisk && st.Elsewhere != ""
}

// modelMenu is a card's ⋯ and context menu: its Settings, deleting
// what it downloaded or the model, hiding it.
func (a *app) modelMenu(mn *ui.Menu, m models.Model, st models.Status) {
	if st.Installed && modelKnobs(m.ID) != nil {
		mn.Item(i18n.T("Settings")).OnClick(func() {
			a.openModelSettings(m.ID) // models_settings_view.go
		})
	}
	switch {
	case st.Installed:
		label := i18n.T("Delete")
		if m.Borrowed { // the files are the other app's: VoxtMini lets go of it
			label = i18n.T("Remove")
		}
		mn.Item(label).Disabled(a.modelDeciding == m.ID).OnClick(func() {
			a.askDeleteModel(m.ID) // models_delete.go
		})
	case !st.Downloading && !m.Borrowed && !st.OnDisk && st.Done > 0 && st.Elsewhere == "":
		mn.Item(i18n.T("Delete the partial download")).OnClick(func() {
			a.deleteModel(m.ID, fammodels.ThisApp)
		})
	}
	a.hideMenu(mn, m.ID, uitext.ModelName(m.ID)) // models_hide.go
}

// modelChips are the chips after a model's name: Recommended,
// Experimental, Hidden, and Installed.
func modelChips(m models.Model, st models.Status, hidden bool) {
	c := ui.Current()
	k := tok(curTheme(c))
	if m.Recommended {
		tagChip(i18n.T("Recommended"))
	}
	if m.Experimental {
		tagChip(i18n.T("Experimental")).Tooltip(i18n.T("VoxtMini should run it, but it was not yet checked on a Mac. Tell us how it works."))
	}
	if hidden {
		tagChip(i18n.T("Hidden"))
	}
	if st.Installed {
		statusMark(icons.CheckCircle, k.Success, i18n.T("Installed")).Style(s.NoShrink(true))
	}
}

// modelSizeText is a model's size, or how much of it came.
func modelSizeText(m models.Model, st models.Status) string {
	size := uitext.HumanBytes(m.Size())
	switch {
	case st.Downloading:
		return i18n.T("Downloading: %s of %s (%s)", uitext.HumanBytes(st.Done), uitext.HumanBytes(st.Total), fmt.Sprintf("%d%%", percent(st.Done, st.Total)))
	case st.Installed || st.OnDisk:
		return size
	case st.Done > 0 && st.Elsewhere == "":
		return i18n.T("Stopped: %s of %s downloaded", uitext.HumanBytes(st.Done), size)
	}
	return i18n.T("%s download", size)
}

// percent is done of total in whole percents (0 without a total).
func percent(done, total int64) int {
	if total <= 0 {
		return 0
	}
	return int(done * 100 / total)
}

// modelFamilyText is what the family says of a model ("" nothing): a
// borrowed model VoxtMini does not use yet, one it shares with other apps
// (neither names the apps, actnowkit v0.22.1: the list grows with the
// family), another app downloading what VoxtMini's download waits for or
// the model itself, or the app that deleted it for all apps.
func modelFamilyText(m models.Model, st models.Status) string {
	switch {
	case (m.Borrowed || st.OnDisk) && !st.Installed:
		if len(st.Users) == 0 {
			return i18n.T("Already on this Mac")
		}
		return i18n.T("Installed · Shared across ActNow")
	case st.Installed && len(st.Users) > 0:
		return i18n.T("Shared across ActNow")
	case st.Downloading && st.WaitingFor != "":
		return i18n.T("Downloading in %s… %d%%", ownerName(st.WaitingFor), percent(st.Done, st.Total))
	case !st.Downloading && !st.OnDisk && st.Elsewhere != "":
		return i18n.T("Downloading in %s…", ownerName(st.Elsewhere))
	case !st.Downloading && !st.OnDisk && st.DeletedBy != "":
		return i18n.T("Deleted in %s", ownerName(st.DeletedBy))
	}
	return ""
}

// ownerName is the name of the family app of bundleID for a sentence:
// "AudioSmith", "another app" when the holder of a lock is unknown.
func ownerName(bundleID string) string {
	if bundleID == "" || bundleID == hfhub.UnknownOwner {
		return i18n.T("another app")
	}
	return actnow.AppName(bundleID)
}

// modelMemText says a loaded model's memory use (0: not measured).
func modelMemText(b int64) string {
	if b <= 0 {
		return i18n.T("Loaded")
	}
	return i18n.T("Loaded · %s in memory", uitext.MemoryBytes(b))
}

// modelActions is a card's button for the model's state: Cancel while
// it downloads, Use it for another app's model on this Mac, Download (or
// Resume, Download again) before it is installed; none once installed.
func (a *app) modelActions(m models.Model, st models.Status, name string) {
	switch {
	case st.Downloading:
		ui.Button(i18n.T("Cancel")).Key("cancel").Label(i18n.T("Cancel downloading %s", name)).OnClick(func() {
			a.cancelModel(m.ID)
		})
	case st.Installed:
	case m.Borrowed || st.OnDisk: // another app's on this Mac: VoxtMini's once used
		if st.OnDisk {
			ui.Button(i18n.T("Use it")).Key("use").Label(i18n.T("Use %s", name)).OnClick(func() {
				a.useModel(m.ID)
			})
		}
	default:
		elsewhere := st.Elsewhere != ""
		label := i18n.T("Download")
		switch {
		case st.DeletedBy != "":
			label = i18n.T("Download again")
		case st.Done > 0 && !elsewhere:
			label = i18n.T("Resume")
		}
		if st.Err == nil { // a failure: the notice's Try again
			secondaryIconButton(icons.DownloadMinimalistic, label).Key("download").Label(i18n.T("Download %s", name)).Disabled(elsewhere).OnClick(func() {
				a.downloadModel(m.ID)
			})
		}
	}
}
