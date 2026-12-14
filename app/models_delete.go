package main

// Deleting a model from the Local models page by the ActNow family's
// rules (family spec §7.6, §7.10.3): VoxtMini first weighs what deleting
// would do (models.Manager.Decide, off the main thread). When no other
// app uses the model, the usual confirmation deletes it; when one does,
// "Remove from VoxtMini" (the default) drops VoxtMini's claim and keeps
// the files for it, and "Delete for all apps" asks once more, then
// deletes the files whoever uses them (the others see a tombstone). The
// model's runtime lets it go first (local.Library.Delete).

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/uitext"
	fammodels "github.com/hehehai/actnowkit/models"
)

// sharedDelete is the deletion of a model other apps use, as confirmed.
type sharedDelete struct {
	id    string
	apps  []string // the other apps' names
	bytes int64    // its files
	// forAll: the second step, "Delete for all apps" confirming.
	forAll bool
}

// askDeleteModel weighs deleting model id, then asks: the plain
// confirmation, or the family's when another app uses it.
func (a *app) askDeleteModel(id string) {
	if a.modelDeciding != "" {
		return
	}
	a.modelDeciding = id
	m := a.models
	a.async(func() {
		d, err := m.Decide(id)
		a.post(func() {
			a.modelDeciding = ""
			switch {
			case err != nil:
				a.toast(i18n.T("Could not delete the model: %v", err))
			case d.InUse():
				a.modelShared = &sharedDelete{id: id, apps: d.UserNames(), bytes: d.Status.Bytes}
			default:
				a.modelAsk, a.modelAskFree = id, d.FreeBytes
			}
		})
	})
}

// deleteModel removes model id from VoxtMini (scope: its files only when
// no other ActNow app uses them, or for all apps), after its runtime let
// it go (local.Library.Delete), and says what happened when the files
// stayed.
func (a *app) deleteModel(id string, scope fammodels.Scope) {
	del := a.models.Delete
	if lib, ok := a.localLibrary(); ok {
		del = lib.Delete
	}
	a.async(func() {
		res, err := del(context.Background(), id, scope)
		a.post(func() {
			if msg := deleteOutcome(id, res, err); msg != "" {
				a.toast(msg)
			}
			a.modelsChanged()
		})
	})
}

// deleteOutcome is what to tell after deleting model id ("" nothing): a
// failure (another app holds the model), or why its files stayed.
func deleteOutcome(id string, res []fammodels.Result, err error) string {
	name := uitext.ModelName(id)
	if bid, busy := models.Busy(err); busy {
		if bid == "" {
			return i18n.T("Another app is downloading or using this model. Try again later.")
		}
		return i18n.T("%s is downloading or using this model. Try again later.", ownerName(bid))
	}
	if err != nil {
		return i18n.T("Could not delete the model: %v", err)
	}
	if len(res) == 0 || res[0].Deleted {
		return ""
	}
	r := res[0]
	if len(r.OwnModels) > 0 {
		var names []string
		for _, m := range r.OwnModels {
			names = append(names, uitext.ModelName(m))
		}
		return i18n.T("%s was removed. Its files stay: %s uses them too.", name, uitext.Names(names))
	}
	if apps := r.Decision.UserNames(); len(apps) > 0 {
		return i18n.T("%s was removed from VoxtMini. Its files stay on this Mac for %s.", name, uitext.Names(apps))
	}
	return ""
}

// useModel claims a model another app installed for VoxtMini ("Use it").
func (a *app) useModel(id string) {
	m := a.models
	a.async(func() {
		err := m.Use(context.Background(), id)
		a.post(func() {
			if err != nil {
				a.toast(i18n.T("Could not use the model: %v", err))
			}
			a.modelsChanged()
		})
	})
}

// modelDeleteDialogs are the confirmations of a deletion.
func (a *app) modelDeleteDialogs() {
	a.modelDeleteDialog()
	a.modelSharedDialog()
}

// modelDeleteDialog confirms deleting a model no other app uses.
func (a *app) modelDeleteDialog() {
	c := ui.Current()
	t := curTheme(c)
	if a.modelAsk == "" {
		return
	}
	id := a.modelAsk
	openSig := ui.NewSignal(true)
	ui.Watch(openSig.Get, func(v, _ bool) {
		if !v && a.modelAsk != "" {
			a.modelAsk = ""
			a.bump()
		}
	})
	a.modal("model-delete", openSig, func() {
		m, _ := models.Lookup(id)
		free := a.modelAskFree
		if free <= 0 {
			free = m.Size()
		}
		ui.Text(i18n.T("Delete %s?", uitext.ModelName(id))).Style(s.FontWeight(s.Bold))
		ui.Text(i18n.T("This frees %s. You can download it again later.", uitext.HumanBytes(free))).Style(s.Width(px(t, 380)))
		ui.Row().Style(s.Gap(px(t, sp2)), s.Justify(s.End)).Children(func() {
			ui.Button(i18n.T("Cancel")).Key("model-ask-cancel").AutoFocus().OnClick(func() {
				a.modelAsk = ""
				a.bump()
			})
			recordButton(i18n.T("Delete")).Key("model-ask-del").Label(i18n.T("Delete %s", uitext.ModelName(id))).OnClick(func() {
				a.modelAsk = ""
				a.deleteModel(id, fammodels.ThisApp)
				a.bump()
			})
		})
	})
}

// modelSharedDialog confirms deleting a model other apps use too (spec
// §7.10.3): Remove from VoxtMini (the default) keeps its files; Delete for
// all apps… asks again, then deletes them.
func (a *app) modelSharedDialog() {
	c := ui.Current()
	t := curTheme(c)
	sd := a.modelShared
	if sd == nil {
		return
	}
	openSig := ui.NewSignal(true)
	ui.Watch(openSig.Get, func(v, _ bool) {
		if !v && a.modelShared != nil {
			a.modelShared = nil
			a.bump()
		}
	})
	a.modal("model-shared", openSig, func() {
		name, apps, size := uitext.ModelName(sd.id), uitext.Names(sd.apps), uitext.HumanBytes(sd.bytes)
		if sd.forAll {
			ui.Text(i18n.T("Delete \"%s\" for all apps?", name)).Style(s.FontWeight(s.Bold))
			ui.Text(i18n.T("%s will need to download it again (%s).", apps, size)).Style(s.Width(px(t, 400)))
			ui.Row().Style(s.Gap(px(t, sp2)), s.Justify(s.End)).Children(func() {
				ui.Button(i18n.T("Cancel")).Key("model-all-cancel").AutoFocus().OnClick(func() {
					a.modelShared = nil
					a.bump()
				})
				recordButton(i18n.T("Delete")).Key("model-all-del").Label(i18n.T("Delete %s for all apps", name)).OnClick(func() {
					a.modelShared = nil
					a.deleteModel(sd.id, fammodels.AllApps)
					a.bump()
				})
			})
			return
		}
		ui.Text(i18n.T("Remove \"%s\" from VoxtMini?", name)).Style(s.FontWeight(s.Bold))
		ui.Text(i18n.N(len(sd.apps), "%s also uses this model, so its files (%s) stay on this Mac.",
			"%s also use this model, so its files (%s) stay on this Mac.", apps, size)).Style(s.Width(px(t, 400)))
		ui.Row().Style(s.Gap(px(t, sp2)), s.Justify(s.End), s.Wrap(true)).Children(func() {
			ui.Button(i18n.T("Cancel")).Key("model-shared-cancel").OnClick(func() {
				a.modelShared = nil
				a.bump()
			})
			ui.Button(i18n.T("Delete for all apps")).Key("model-shared-all").OnClick(func() {
				next := *sd
				next.forAll = true
				a.modelShared = &next
				a.bump()
			})
			primaryButton(i18n.T("Remove from VoxtMini")).Key("model-shared-rm").AutoFocus().OnClick(func() {
				a.modelShared = nil
				a.deleteModel(sd.id, fammodels.ThisApp)
				a.bump()
			})
		})
	})
}

// keptModelsText is the erase confirmation's line on the models other
// apps use, which stay (spec §7.6 step 3; "" none).
func keptModelsText(ids []string, bytes int64) string {
	if len(ids) == 0 {
		return ""
	}
	var names []string
	for _, id := range ids {
		names = append(names, uitext.ModelName(id))
	}
	return i18n.T("These models are also used by other ActNow apps and will be kept: %s (%s)",
		strings.Join(names, i18n.X("list", ", ")), uitext.HumanBytes(bytes))
}
