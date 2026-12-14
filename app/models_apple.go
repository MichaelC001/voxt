package main

// Apple's models on the Models page (models_view.go's "Built into
// macOS" section, docs/apple-models.md): one card per tab, Apple Speech
// or Apple Intelligence, once the helper said what this Mac has
// (a.appleSt, apple_link.go). A card says whether the model can be used
// and why not; Apple Speech's lists its languages, downloads the user's
// through Apple, and asks for Speech Recognition.

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/apple"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/permission"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// appleIDs are the tab's Apple models the page shows: none before the
// helper said anything (no helper yet, or an older one).
func (a *app) appleIDs() []string {
	if !a.appleSt.Known {
		return nil
	}
	if a.mdTab == 1 {
		return []string{apple.IntelligenceID}
	}
	return []string{apple.SpeechID}
}

// appleReady says whether Apple's model id can be used now, and why not.
func (a *app) appleReady(id string) (bool, string) {
	st := a.appleSt
	if id == apple.IntelligenceID {
		if st.IntelligenceReady() {
			return true, ""
		}
		return false, uitext.AppleReasonText(st.IntelligenceReason())
	}
	switch {
	case st.Speech.Engine == "":
		return false, uitext.AppleReasonText(st.Speech.Reason)
	case !st.SpeechReady():
		return false, i18n.T("None of its languages is on this Mac yet.")
	}
	return true, ""
}

// appleCard is one of Apple's models.
func (a *app) appleCard(id string) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	name := uitext.ModelName(id)
	hidden := a.prefs.Models.IsHidden(id)
	ready, why := a.appleReady(id)
	ic := icons.Soundwave
	if id == apple.IntelligenceID {
		ic = icons.ChatRoundLine
	}
	el := card().Key("apple-card-" + id)
	if hidden {
		el.Style(s.Opacity(0.6))
	}
	el.ContextMenu(a.popupMenu(func(mn *ui.Menu) { a.appleMenu(mn, id) }))
	el.Children(func() {
		ui.Row().Style(s.Gap(px(t, sp3)), s.Align(s.Start)).Children(func() {
			ui.Icon(ic.Linear).Style(s.Width(px(t, 20)), s.Height(px(t, 20)), s.TextColor(k.Text2), s.NoShrink(true), s.Margin(px(t, 1), 0, 0, 0))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(px(t, 2))).Children(func() {
				ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(name).Style(s.FontWeight(600))
					if hidden {
						tagChip(i18n.T("Hidden"))
					}
					if ready {
						statusMark(icons.CheckCircle, k.Success, i18n.T("Ready"))
					} else {
						statusMark(icons.DangerTriangle, k.Warning, i18n.T("Not available"))
					}
				})
				truncText(uitext.ModelAbout(id))
				ui.Row().Style(s.Gap(px(t, 4)), s.Align(s.Center)).Children(func() {
					ui.Icon(icons.Global.Linear).Style(s.Width(px(t, 14)), s.Height(px(t, 14)), s.TextColor(k.Text2), s.NoShrink(true))
					caption(a.appleLanguagesLine(id)).Style(s.MinWidth(0)) // each language's state: all of it
				})
				if why != "" {
					caption(why)
				}
			})
			ui.Row().Key("actions").Style(s.Gap(px(t, sp2)), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				if id == apple.SpeechID {
					a.appleSpeechActions()
				}
				a.moreMenu(i18n.T("More actions for %s", name), func(mn *ui.Menu) { a.appleMenu(mn, id) }).Key("more")
			})
		})
		if id == apple.SpeechID {
			a.appleSpeechNotices()
		}
	})
}

// appleMenu is an Apple card's ⋯ and context menu: Apple
// Intelligence's Settings, Hide.
func (a *app) appleMenu(mn *ui.Menu, id string) {
	if modelKnobs(id) != nil {
		mn.Item(i18n.T("Settings")).OnClick(func() {
			a.openModelSettings(id) // models_settings_view.go
		})
	}
	a.hideMenu(mn, id, uitext.ModelName(id))
}

// appleLanguagesLine is the card's languages: Apple Speech's with their
// state on this Mac.
func (a *app) appleLanguagesLine(id string) string {
	if id != apple.SpeechID || a.appleSt.Speech.Engine == "" {
		return uitext.AppleLanguages()
	}
	var parts []string
	for _, loc := range apple.Locales {
		state, _ := uitext.AppleLocaleState(a.appleSt.LocaleStatus(loc))
		parts = append(parts, i18n.T("%s: %s", uitext.AppleLocaleName(loc), state))
	}
	return strings.Join(parts, " · ")
}

// appleSpeechActions are Apple Speech's buttons: download the user's
// languages, allow Speech Recognition.
func (a *app) appleSpeechActions() {
	if a.appleSt.Speech.Engine == "" {
		return
	}
	if a.perms.speech == permission.NotDetermined && a.hstatus.Has(proto.MethodPermissionsRequest) {
		ghostButton(i18n.T("Allow speech recognition")).Key("apple-allow").OnClick(func() {
			a.askPermission(proto.PermissionSpeechRecognition)
		})
	}
	if len(a.appleToDownload()) > 0 && !a.appleDl.busy {
		secondaryIconButton(icons.DownloadMinimalistic, i18n.T("Download languages")).Key("apple-dl").
			Tooltip(i18n.T("Apple downloads your languages for its speech recognition.")).OnClick(func() {
			a.downloadAppleLanguages()
		})
	}
}

// appleSpeechNotices are Apple Speech's download bar, its failure, and
// Speech Recognition refused.
func (a *app) appleSpeechNotices() {
	if a.appleDl.busy {
		ui.ProgressBar(a.appleDl.fraction).Label(i18n.T("Downloading languages for Apple Speech"))
	}
	if err := a.appleDl.err; err != nil {
		notice("apple-dl-err", noticeError, i18n.T("Apple could not download the languages. Try again later."), err.Error(), nil, nil)
	}
	if a.appleSt.Speech.Engine != "" && (a.perms.speech == permission.Denied || a.perms.speech == permission.Restricted) {
		notice("apple-perm", noticeWarn, i18n.T("Speech recognition is not allowed."), "", func() {
			ui.Button(i18n.T("Open Permissions")).Key("apple-perm-open").OnClick(func() {
				a.navigate("/settings/permissions")
			})
		}, nil)
	}
}
