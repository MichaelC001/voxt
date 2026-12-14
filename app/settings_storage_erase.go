package main

// Settings → Storage's model folder and its Erase everything (family spec
// §7.6 step 3). The models are in the ActNow family's library, not in
// VoxtMini's data folder, and not VoxtMini's alone: erasing removes from it
// each model VoxtMini claims, deleting the files only of those no other
// family app uses, and says which stay; then VoxtMini's files in the
// family directory (its claims, manifest and runtime file) go. Only then
// does VoxtMini restart, and the start erases the data folder and the logs
// (internal/datadir).

import (
	"context"
	"log"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/actnow"
	"github.com/hehehai/VoxtMini/internal/datadir"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/uitext"
	fammodels "github.com/hehehai/actnowkit/models"
	"github.com/hehehai/actnowkit/registry"
	famruntime "github.com/hehehai/actnowkit/runtime"
)

// modelFolderRows are the model library's folder, shared by the family,
// and the room VoxtMini's models take in it (r nil: still measuring). With
// no other ActNow app installed and nothing shared, the family goes
// unsaid: one row of VoxtMini's models.
func (a *app) modelFolderRows(r *storageReport, open func(key, dir string)) {
	c := ui.Current()
	t := curTheme(c)
	hub := a.models.Hub()
	others := a.familyOthers()
	note := ""
	if others {
		note = i18n.T("Shared by all ActNow apps")
	}
	sectionTitle(i18n.T("Model folder"))
	settingRowNote("st-models", uitext.ShortPath(hub), note, func() {
		open("st-open-models", hub)
	})
	if fam := a.fam; fam != nil && !fam.ReadOnly() {
		// Time Machine (family spec §7.12): the family's models.backup,
		// off by default.
		on := fam.Backup()
		hint := ""
		if others {
			hint = i18n.T("Applies to all ActNow apps.")
		}
		settingRow("st-models-backup", i18n.T("Back up models with Time Machine"), hint, func() {
			sig := ui.NewSignal(on)
			ui.Switch(sig, "").Key("st-models-backup-switch").OnChange(func() {
				v := sig.Peek()
				a.async(func() {
					if err := fam.SetBackup(context.Background(), v); err != nil {
						log.Printf("family: Time Machine: %v", err)
					}
				})
			})
		})
	}
	if r == nil {
		return
	}
	type useRow struct {
		title string
		bytes int64
	}
	rows := []useRow{{i18n.T("Used by VoxtMini"), r.modelsMine}}
	if others || r.modelsShared > 0 {
		rows = []useRow{{i18n.T("Only VoxtMini"), r.modelsMine}, {i18n.T("Shared across ActNow"), r.modelsShared}}
	}
	ui.Box().Key("st-models-use").Style(s.Columns(s.Tracks(s.Fr(1), s.Fixed(px(t, 90)), s.Fixed(px(t, stActionW)))), s.GapX(px(t, sp3)), s.GapY(px(t, 6)), s.Align(s.Center)).Children(func() {
		for _, row := range rows {
			ui.Text(row.title)
			ui.Text(uitext.HumanBytes(row.bytes)).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.End))
			ui.Box()
		}
		if len(r.orphans) > 0 {
			a.orphanRow(r) // settings_storage_orphans.go
		}
	})
}

// askErase opens Erase everything's confirmation, and weighs which of
// VoxtMini's models other apps use (they stay).
func (a *app) askErase() {
	a.resetAsk, a.resetText = "everything", ""
	a.eraseKept, a.eraseKeptBytes = nil, 0
	m, ids := a.models, a.claimedModels()
	a.async(func() {
		var kept []string
		var bytes int64
		for _, id := range ids {
			if d, err := m.Decide(id); err == nil && d.Mine && d.InUse() {
				kept = append(kept, id)
				bytes += d.Status.Bytes
			}
		}
		a.post(func() { a.eraseKept, a.eraseKeptBytes = kept, bytes })
	})
}

// claimedModels are the models VoxtMini claims, and those it began to
// download (what erasing removes from the library).
func (a *app) claimedModels() []string {
	var ids []string
	for _, m := range a.models.Catalog() {
		st := a.modelStatus[m.ID]
		if st.Mine || (!st.OnDisk && st.Done > 0 && st.Elsewhere == "") {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

// eraseAll removes VoxtMini's models from the family's library and its
// files from the family directory, then restarts VoxtMini: the start
// erases the data and the logs (internal/datadir).
func (a *app) eraseAll() {
	home, logs := a.home(), a.logDir
	ids, fam := a.claimedModels(), a.fam
	del := a.models.Delete
	if lib, ok := a.localLibrary(); ok {
		del = lib.Delete // the runtimes let the models go first
	}
	a.resetAsk, a.erasing = "", true
	h := a.lib.store.History()
	a.async(func() {
		eraseFamily(fam, del, ids)
		if h.AudioDir() != h.DefaultAudioDir() {
			// Recordings outside the data folder (history_settings.go):
			// the start's erase does not reach them.
			if _, err := h.DeleteAudio(context.Background()); err != nil {
				log.Printf("erase: recordings: %v", err)
			}
		}
		err := datadir.WriteJSON(filepath.Join(home, datadir.ResetFile), datadir.PendingReset{Everything: true, Also: []string{logs}})
		a.post(func() {
			a.erasing = false
			if err != nil {
				a.toast(i18n.T("Could not erase: %v", err))
				return
			}
			appRelaunch()
		})
	})
}

// eraseFamily removes the models ids from VoxtMini (their files only when
// no other app uses them: models in use elsewhere stay, and so does one
// whose lock another app holds), then VoxtMini's claims, manifest and
// runtime file. Off the main thread.
func eraseFamily(fam *actnow.Family, del func(context.Context, string, fammodels.Scope) ([]fammodels.Result, error), ids []string) {
	ctx := context.Background()
	for _, id := range ids {
		if _, err := del(ctx, id, fammodels.ThisApp); err != nil {
			log.Printf("erase: model %s: %v", id, err)
		}
	}
	if fam.ReadOnly() {
		return
	}
	if err := fam.Store().Remove(); err != nil {
		log.Printf("erase: claims: %v", err)
	}
	if err := registry.Remove(fam.Dir(), fam.BundleID()); err != nil {
		log.Printf("erase: manifest: %v", err)
	}
	if err := famruntime.Remove(fam.Dir(), fam.BundleID()); err != nil {
		log.Printf("erase: runtime file: %v", err)
	}
}

// eraseDialog confirms Erase everything.
func (a *app) eraseDialog() {
	c := ui.Current()
	t := curTheme(c)
	if a.resetAsk != "everything" {
		return
	}
	textSig := bindSig(a, &a.resetText)
	a.resetModal("st-erase-cancel", func() {
		ui.Text(i18n.T("Erase everything?")).Style(s.FontWeight(s.Bold))
		ui.Text(i18n.T("This deletes your history and its recordings, your dictionary, your app enhancement rules, the local models no other ActNow app uses, every setting and the logs. It cannot be undone. VoxtMini restarts as on its first day, and the models download again.")).Style(s.Width(px(t, 420)))
		if kept := keptModelsText(a.eraseKept, a.eraseKeptBytes); kept != "" { // models_delete.go
			ui.Text(kept).Style(s.Width(px(t, 420)))
		}
		ui.Text(i18n.T("Type DELETE to confirm.")).Style(s.FontSize(px(t, fsCaption)), s.TextColor(s.Palette.TextMuted))
		ui.TextInput(textSig).Placeholder("DELETE").OnChange(func() {
			a.resetText = textSig.Peek()
		}).Key("st-erase-text").Style(s.Width(px(t, 200))).Label(i18n.T("Type DELETE to confirm."))
	}, func(*ui.Signal[bool]) {
		recordButton(i18n.T("Erase and restart")).Key("st-erase-ok").Disabled(func() bool {
			return strings.TrimSpace(textSig.Get()) != "DELETE" || a.erasing
		}).OnClick(a.eraseAll)
	})
}
