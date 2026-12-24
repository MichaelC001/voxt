package main

// The setup guide's steps (onboarding.go): welcome, a try, and what
// else there is; the models' step is onboarding_models.go.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// obRow is a line of the guide: an icon, a title and a line under it.
func obRow(key string, ic icons.Icon, title, detail string) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ui.Row().Key(key).Style(s.Gap(px(t, sp3)), s.Align(s.Start), s.Padding(px(t, 6), 0)).Children(func() {
		ui.Icon(ic.Linear).Style(s.Width(px(t, 20)), s.Height(px(t, 20)), s.TextColor(k.Text2), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(px(t, 2))).Children(func() {
			ui.Text(title).Style(s.FontWeight(600))
			if detail != "" {
				ui.Text(detail).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text2))
			}
		})
	})
}

// obWelcomeStep is the privacy promise.
func (a *app) obWelcomeStep() {
	obRow("ob-p-local-models", modelsIcon, i18n.T("Your audio and text stay on this Mac"),
		i18n.T("The models run here. No account, no server, no analytics."))
	obRow("ob-p-local", icons.Database, i18n.T("History stays on this Mac"),
		i18n.T("Results, and recordings if you choose, are kept only here."))
	obRow("ob-p-urls", appEnhancementIcon, i18n.T("Browser addresses only pick your rules"),
		i18n.T("The tab's address only picks App enhancement rules; no model sees it."))
}

// obTryStep is a try step: the shortcut, a sample, the Try area, and
// the result once it passed.
func (a *app) obTryStep() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	kind, _ := obStepKind(a.ob.step)
	feature := string(kind)
	step := a.ob.step
	// The shortcut.
	ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
		hs := hotkey.HotkeysOf(a.prefs.Features, feature)
		if len(hs) == 0 {
			caption(i18n.T("%s has no shortcut: use Start, and add one on its page.", uitext.KindTitle(kind)))
			return
		}
		caption(i18n.T("Shortcut"))
		h := hs[0]
		ui.Text(uitext.HotkeyText(h.Keys)).Style(s.FontSize(px(t, fsCaption)), s.Font("monospace"), s.Padding(px(t, 2), px(t, 8)), s.Radius(px(t, radiusChip)), s.Background(k.Hover))
		caption(uitext.TriggerHowText(h.Trigger))
		if hotkey.NeedsTap(h) && !a.hotkeys.Installed {
			warnLine(i18n.T("This shortcut needs Accessibility; Start works now."))
		}
	})
	problemLines(a.conflictLines(feature, 0)) // another ActNow app's keys too
	if a.ob.passed[step] {
		notice("ob-passed", noticeOK, i18n.T("It works. Continue, or try again."), "", nil, nil)
	}
	// A sample.
	switch kind {
	case store.KindTranscribe:
		obSample("ob-sample", i18n.T("Read this, or say anything"), i18n.T("Um, so the design review moves to Thursday afternoon, no, Friday morning, and I'll send the agenda tonight."), nil)
	case store.KindTranslate:
		target := session.TranslateTarget(a.prefs, i18n.Locale(), "")
		sample := i18n.T("Let's go camping in the mountains this weekend; remember to bring a warm jacket and a torch.")
		obSample("ob-sample", i18n.T("Sample text · into %s", uitext.TargetLanguageLabel(target)), sample, func() {
			uiButton(i18n.T("Translate this text")).Key("ob-translate-sample").Disabled(a.sess.State.Live()).OnClick(func() {
				a.obTry(sample)
			})
		})
	case store.KindRewrite:
		obSample("ob-sample", i18n.T("Say, for example"), i18n.T("Write a short note to the team saying I'll be ten minutes late to the stand-up."), nil)
	}
	if a.ob.hint != "" {
		warnLine(a.ob.hint)
	}
	id := a.ob.tries[step]
	a.tryCard(tryOpts{
		prefix: "ob-" + uitext.FeaturePrefix(feature), feature: feature, mine: id != "" && a.sess.ID == id,
		block: &a.ob.block, start: func() *sessionNotice { return a.obTry("") },
	})
}

// obSample is a sample text in a grey card, with a title and an action.
func obSample(key, title, text string, action func()) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	fillCard().Style(s.Padding(px(t, sp3), px(t, sp4)), s.Gap(px(t, sp2))).Children(func() {
		ui.Text(title).Style(s.FontSize(px(t, fsCaption)), s.FontWeight(600), s.TextColor(k.Text2))
		ui.Text(text).Selectable()
		if action != nil {
			ui.Row().Children(action)
		}
	})
}

// obMoreStep introduces App enhancement and the dictionary, and lists
// the shortcuts.
func (a *app) obMoreStep() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	feature := func(key string, ic icons.Icon, title, about, button, path string) {
		card().Children(func() {
			ui.Row().Style(s.Gap(px(t, sp3)), s.Align(s.Start)).Children(func() {
				ui.Icon(ic.Linear).Style(s.Width(px(t, 20)), s.Height(px(t, 20)), s.TextColor(k.Text2), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(px(t, sp2))).Children(func() {
					ui.Text(title).Style(s.FontWeight(600))
					caption(about)
					ui.Row().Children(func() {
						uiButton(button).Key(key + "-open").OnClick(func() {
							a.closeOnboarding()
							a.navigate(path)
						})
					})
				})
			})
		})
	}
	feature("ob-ae", appEnhancementIcon, i18n.T("App enhancement"),
		i18n.T("Rules by app or website: casual in chats, formal in mail, Return after inserting in a messenger."),
		i18n.T("Open App enhancement"), "/app-enhancement")
	feature("ob-dict", dictionaryIcon, i18n.T("Dictionary"),
		i18n.T("Names and jargon, recognised and written your way."),
		i18n.T("Open Dictionary"), "/dictionary")
	sectionTitle(i18n.T("Your shortcuts"))
	a.presetRow("ob-preset") // settings_shortcuts.go
	ui.Column().Key("ob-keys").Style(s.Gap(px(t, sp1))).Children(func() {
		row := func(feature, keys string) {
			ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center)).Children(func() {
				ui.Text(uitext.FeatureTitle(feature)).Style(s.Grow(1), s.MinWidth(0))
				if keys == "" {
					keys = i18n.T("None")
				}
				ui.Text(keys).Style(s.FontSize(px(t, fsCaption)), s.Font("monospace"), s.TextColor(k.Text2))
			})
			problemLines(a.conflictLines(feature, 0)) // another ActNow app's keys too
		}
		for _, f := range hotkey.Features {
			row(f, a.featureKeys(f))
		}
		row(hotkey.PasteLast, uitext.HotkeyText(a.prefs.Features.PasteLast.Keys))
	})
}
