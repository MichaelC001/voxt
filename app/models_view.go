package main

// The Models page's view (/models, docs/models-page.md; Voxt's model
// settings): a switch between speech and language models, the filter
// chips (All, Local, Remote, and Show hidden while any is hidden), then
// the local models, recommended first (models_cards.go), and the remote
// services (remote_page.go's cards). Routes: /models/speech,
// /models/language, /models/local, /models/remote, and the Remote models
// page's /remote, open it on that tab or filter (modelsRoute).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/providers"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// The Models page's filters (modelsState.mdFilter).
const (
	filterAll = iota
	filterLocal
	filterRemote
)

// modelsRoute is where path goes when it is one of the Models page's
// routes: the page, on the tab or filter the path names; false for any
// other path.
func (a *app) modelsRoute(path string) (string, bool) {
	switch path {
	case modelsPath:
	case modelsPath + "/speech":
		a.mdTab = 0
	case modelsPath + "/language":
		a.mdTab = 1
	case modelsPath + "/local":
		a.mdFilter = filterLocal
	case remotePath, modelsPath + "/remote":
		a.mdFilter = filterRemote
	default:
		return "", false
	}
	return modelsPath, true
}

// modelsList is what one tab of the page lists, as the filter and the
// hidden models leave it (memory only).
type modelsList struct {
	rec, more     []string           // the local models: recommended, the others
	apples        []string           // Apple's models (apple.SpeechID…), models_apple.go
	mine, rest    []providers.Preset // the remote services: set up, not
	local, remote int                // how many of each are not hidden
	hidden        int                // how many are hidden
}

// modelsKinds are the tab's kinds of model and of remote service.
func (a *app) modelsKinds() (models.Kind, providers.Kind) {
	if a.mdTab == 1 {
		return models.LLM, providers.LLM
	}
	return models.ASR, providers.ASR
}

// listModels is the tab's list: hidden entries only with Show hidden.
func (a *app) listModels() modelsList {
	kind, pkind := a.modelsKinds()
	var l modelsList
	show := func(key string, filter int) bool {
		if a.prefs.Models.IsHidden(key) {
			l.hidden++
			if !a.mdShowHidden {
				return false
			}
		} else if filter == filterLocal {
			l.local++
		} else {
			l.remote++
		}
		return a.mdFilter == filterAll || a.mdFilter == filter
	}
	for _, m := range models.Catalog() {
		if m.Kind != kind || m.Borrowed && !a.modelStatus[m.ID].OnDisk { // another app's: only when it is on this Mac
			continue
		}
		if !show(m.ID, filterLocal) {
			continue
		}
		if m.Recommended {
			l.rec = append(l.rec, m.ID)
		} else {
			l.more = append(l.more, m.ID)
		}
	}
	for _, id := range a.appleIDs() { // models_apple.go
		if show(id, filterLocal) {
			l.apples = append(l.apples, id)
		}
	}
	presets := providers.Presets(pkind)
	l.rest = presets[:0] // compact the page's copy in place
	for _, pr := range presets {
		if !show(settings.HiddenRemote(string(pkind), pr.ID), filterRemote) {
			continue
		}
		if _, ok := providers.Setup(a.prefs, pkind, pr.ID); ok {
			l.mine = append(l.mine, pr)
		} else {
			l.rest = append(l.rest, pr)
		}
	}
	return l
}

func (a *app) modelsPage() {
	c := ui.Current()
	t := curTheme(c)
	pageHeaderTip(i18n.T("Models"), i18n.T("Local models run on this Mac. A remote service gets your audio or text only for a feature you choose it for."), func() {
		ghostButton(i18n.T("Network")).Key("models-net").Tooltip(i18n.T("How model downloads and remote services reach the internet")).OnClick(func() {
			a.openNetwork()
		})
	})
	_, pkind := a.modelsKinds()
	ui.ScrollView().Key("models-scroll").TrackScroll(a.scrollOf("page/models")).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Padding(0, px(t, sp6), px(t, sp6)), s.Gap(px(t, sp3)), s.MaxWidth(px(t, 880))).Children(func() {
			l := a.listModels()
			a.modelsToolbar(l)
			key := itoa(a.mdTab) + "/" + itoa(a.mdFilter)
			if a.mdShowHidden {
				key += "/hidden"
			}
			ui.Column().Style(s.Gap(px(t, sp3)), a.fades.pageTab.show(key)).Children(func() {
				if len(l.rec)+len(l.apples)+len(l.more)+len(l.mine)+len(l.rest) == 0 {
					emptyState(icons.EyeClosed, i18n.T("Every model here is hidden"), i18n.T("Show the hidden models to bring one back."), nil)
				}
				if len(l.rec) > 0 {
					sectionTitleTip(i18n.T("Recommended"), a.modelsTip())
					for _, id := range l.rec {
						a.modelCard(id)
					}
				}
				if len(l.apples) > 0 {
					sectionTitleTip(i18n.T("Built into macOS"), i18n.T("Nothing to download; they run on this Mac."))
					for _, id := range l.apples {
						a.appleCard(id) // models_apple.go
					}
				}
				if len(l.more) > 0 {
					sectionTitleTip(i18n.T("More models"), i18n.T("Experimental ones are not yet checked on a Mac."))
					for _, id := range l.more {
						a.modelCard(id)
					}
				}
				if len(l.mine)+len(l.rest) > 0 {
					a.providerCards(pkind, l.mine, l.rest) // remote_page.go
				}
				if a.mdFilter != filterRemote {
					a.modelsAdvanced() // models_keep.go
				}
			})
		})
	})
	a.modelDeleteDialogs()  // models_delete.go
	a.networkDialog()       // models_network.go
	a.providerDialogView()  // remote_dialog.go
	a.modelSettingsDialog() // models_settings_view.go
}

// modelsTip is the ⓘ of the Recommended section: what the tab's models do.
func (a *app) modelsTip() string {
	if a.mdTab == 1 {
		return i18n.T("Without one, Transcribe types the text as recognised.")
	}
	return i18n.T("Every feature needs one to work by voice.")
}

// modelsToolbar is the page's one toolbar row: the speech / language
// switch on the left, the filter's chips on the right (All, Local,
// Remote with their counts, and Show hidden while the tab hides any).
// In a narrow window the chips wrap under the switch, still on the right.
func (a *app) modelsToolbar(l modelsList) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Key("models-toolbar").Style(s.Wrap(true), s.GapX(px(t, sp3)), s.GapY(px(t, sp2)), s.Align(s.Center)).Children(func() {
		tabSig := bindSig(a, &a.mdTab)
		ui.Segmented(tabSig, i18n.T("Speech models"), i18n.T("Language models")).Key("models-tab").Label(i18n.T("Kind of model")).Style(s.NoShrink(true)).OnChange(func() {
			a.mdTab = tabSig.Get()
			a.bump()
		})
		a.modelsFilterChips(l)
	})
}

// modelsFilterChips is the filter's chips, as one group.
func (a *app) modelsFilterChips(l modelsList) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Key("models-filter").Style(s.Gap(px(t, sp1)), s.Align(s.Center), s.Wrap(true), s.Justify(s.End), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
		for i, label := range []string{i18n.T("All"), i18n.T("Local"), i18n.T("Remote")} {
			n := []int{l.local + l.remote, l.local, l.remote}[i]
			idx := i
			chip(label, itoa(n), a.mdFilter == idx).Key("models-filter-" + itoa(idx)).OnClick(func() {
				a.mdFilter = idx
				a.bump()
			})
		}
		if l.hidden > 0 {
			chip(i18n.T("Show hidden"), itoa(l.hidden), a.mdShowHidden).Key("models-show-hidden").
				Tooltip(i18n.T("Hidden models are left out of this list and of the features' model choices. Their files stay on this Mac.")).OnClick(func() {
				a.mdShowHidden = !a.mdShowHidden
				a.bump()
			})
		}
	})
}
