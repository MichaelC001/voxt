package main

// Settings → Feedback: this Mac's feedback (the window's HistoryPanel,
// with the button opening the feedback window), the web form and the
// GitHub issue (feedback_window.go makes the window).

import (
	"github.com/egoist/mygo/ui"

	"github.com/hehehai/VoxtMini/internal/i18n"
)

// feedbackSection builds Settings → Feedback.
func (a *app) feedbackSection() {
	if a.fbWin != nil {
		sectionTitle(i18n.T("Your feedback"))
		ui.Column().Key("fb-panel-box").Children(func() { a.fbWin.HistoryPanel() })
	}
	a.fbOtherWays()
}

// fbOtherWays: the site's form, and an issue on GitHub (public).
func (a *app) fbOtherWays() {
	sectionTitle(i18n.T("Other ways"))
	settingRowNote("fb-web", i18n.T("Send feedback on the web"), "actnow.dev", func() {
		uiButton(i18n.T("Open")).Key("fb-web-open").OnClick(func() {
			openExternal(a.fbWebURL())
		})
	})
	settingRowNote("fb-github", i18n.T("Or open an issue on GitHub"), i18n.T("Public: anyone can read it. Settings → About → Report a bug fills in the diagnostics."), func() {
		uiButton(i18n.T("Open GitHub")).Key("fb-github-open").OnClick(func() {
			openExternal(issuesURL)
		})
	})
}
