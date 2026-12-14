package main

// Settings → Privacy: nothing leaves this Mac (the models run here; the
// network is for update checks and model downloads only), and what
// VoxtMini keeps here: the history, its recordings, the text in the logs.
// Where the recordings go and how long the history keeps entries are in
// the History settings dialog (history_settings.go), which a row opens.

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
)

func (a *app) privacySettings() {
	c := ui.Current()
	t := curTheme(c)
	sectionTitle(i18n.T("Your data"))
	ui.Column().Key("priv-list").Style(style.Gap(px(t, sp1))).Children(func() {
		for _, s := range []string{
			i18n.T("Recordings and text stay on this Mac, unless you choose a remote service for a feature."),
			i18n.T("Online only for updates, model downloads and the remote services you choose."),
			i18n.T("The browser tab's address only picks App enhancement rules; no model sees it."),
			i18n.T("No usage data, crash reports or identifiers are collected."),
		} {
			ui.Text("• "+s).Style(style.FontSize(px(t, fsCaption)), style.TextColor(style.Palette.TextMuted))
		}
	})

	sectionTitle(i18n.T("Kept on this Mac"))
	settingRow("priv-history", i18n.T("Keep a history"), "", func() {
		a.settingSwitch(&a.settingsForm.keepHistory, func(s *settings.Settings, on bool) {
			s.Privacy.KeepHistory = on
			if !on {
				s.Privacy.KeepAudio = false
			}
		}).Key("priv-history").Label(i18n.T("Save each result"))
	})
	a.keepAudioRow("priv-audio")
	buttonRow("priv-hist-settings", i18n.T("History settings"), "", i18n.T("Open")).
		OnClick(a.showHistorySettings)
	buttonRow("priv-clear", i18n.T("Clear the history"), i18n.T("Recordings too. The dictionary and settings stay."), i18n.T("Clear")).
		OnClick(func() {
			a.clearHistoryAsk = true
			a.bump()
		})

	sectionTitle(i18n.T("Logs"))
	settingRow("priv-log-text", i18n.T("Write text to the log"), i18n.T("Your words go into the log. Turn it on only to report a problem."), func() {
		a.settingSwitch(&a.settingsForm.logText, func(s *settings.Settings, on bool) { s.Privacy.LogText = on }).
			Key("priv-log-text").Label(i18n.T("Log what was said"))
	})
	a.clearHistoryDialog()
}

// keepAudioRow is shared by Privacy and History settings.
func (a *app) keepAudioRow(key string) {
	settingRow(key, i18n.T("Keep the recordings"), i18n.T("Off: only failed recordings are kept, for 7 days, to retry."), func() {
		a.settingSwitch(&a.settingsForm.keepAudio, func(s *settings.Settings, on bool) { s.Privacy.KeepAudio = on }).
			Key(key).Label(i18n.T("Save each recording")).Disabled(!a.prefs.Privacy.KeepHistory)
	})
}

// clearHistoryDialog confirms Clear the history.
func (a *app) clearHistoryDialog() {
	c := ui.Current()
	t := curTheme(c)
	askSig := bindSig(a, &a.clearHistoryAsk)
	a.modal("clear-history", askSig, func() {
		ui.Text(i18n.T("Clear the history?")).Style(style.FontWeight(style.Bold))
		ui.Text(i18n.T("Every transcription, translation and rewrite, and their recordings, are deleted. This cannot be undone.")).Style(style.Width(px(t, 380)))
		ui.Row().Style(style.Gap(px(t, sp2)), style.Justify(style.End)).Children(func() {
			ui.Button(i18n.T("Cancel")).Key("priv-clear-cancel").AutoFocus().OnClick(func() {
				a.clearHistoryAsk = false
				askSig.Set(false)
			})
			recordButton(i18n.T("Delete the history")).Key("priv-clear-confirm").OnClick(func() {
				a.clearHistoryAsk = false
				askSig.Set(false)
				a.clearHistory()
			})
		})
	})
}

// clearHistory deletes every history entry, in the background.
func (a *app) clearHistory() {
	h := a.lib.store.History()
	a.async(func() {
		n, err := h.DeleteAll(context.Background(), "")
		a.post(func() {
			if err != nil {
				a.toast(i18n.T("Could not clear the history: %v", err))
				return
			}
			a.toast(i18n.N(n, "Deleted %d entry", "Deleted %d entries", n))
			a.historyChanged() // history_page.go
		})
	})
}
