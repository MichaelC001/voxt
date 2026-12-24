package main

// The line under a setting VoxtMini shares with the other ActNow apps
// (family spec §9.3: the interface language under Settings → General,
// the downloads' proxy and source in the Network dialog).

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/actnow"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// familyLine says under a shared setting whether it applies to every
// ActNow app, with the link that changes it (follow), or, once after the
// first start, that the family uses another value (other, §9.4) with
// "Use theirs"; dismiss, when set, closes that notice (×). With no other
// ActNow app installed it says nothing but the conflict (which another
// app's value implies) or a newer app's read-only directory.
func (a *app) familyLine(key, other string, follow func(key string, on bool), dismiss func()) {
	c := ui.Current()
	t := curTheme(c)
	follows := a.prefs.Family.Follows(key)
	if slices.Contains(a.prefs.Family.Conflicts, key) && !follows {
		notice("fam-conflict-"+keySuffix(key), noticeInfo, other, "", func() {
			uiButton(i18n.T("Use theirs")).Key("theirs").OnClick(func() {
				follow(key, true)
			})
		}, dismiss)
		return
	}
	if !a.familyOthers() && !(follows && a.fam.ReadOnly()) {
		return
	}
	ui.Row().Key("fam-line-"+keySuffix(key)).Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.Wrap(true)).Children(func() {
		if follows && a.fam.ReadOnly() {
			caption(i18n.T("Another ActNow app updated the shared format. Update this app to change these settings."))
			return
		}
		if follows {
			caption(i18n.T("Applies to all ActNow apps"))
			ui.Link(i18n.T("Use a different setting for this app"), "").Key("own").Style(style.FontSize(px(t, fsCaption))).OnClick(func() {
				follow(key, false)
			})
			return
		}
		caption(i18n.T("Only VoxtMini uses this setting."))
		ui.Link(i18n.T("Use the same setting as the other ActNow apps"), "").Key("follow").Style(style.FontSize(px(t, fsCaption))).OnClick(func() {
			follow(key, true)
		})
	})
}

// languageFamilyLine is the interface language's line (Settings →
// General). Following or not changes the language at once
// (settingsChanged → applyLocale).
func (a *app) languageFamilyLine() {
	if a.fam == nil {
		return
	}
	fam := a.fam
	a.familyLine(actnow.KeyLanguage, i18n.T("Other ActNow apps use a different language."), func(key string, on bool) {
		a.updateSettings(func(s *settings.Settings) { fam.Follow(s, key, on) })
		a.loadSettingsForm()
	}, func() {
		a.updateSettings(func(s *settings.Settings) {
			s.Family.Conflicts = slices.DeleteFunc(slices.Clone(s.Family.Conflicts), func(k string) bool { return k == actnow.KeyLanguage })
		})
	})
}
