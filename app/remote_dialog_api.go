package main

// A language service's API and web search in the service dialog's
// Advanced section (remote_dialog.go; internal/llm's Responses transport
// and search): the API only for a service that offers both, the switch
// only where the service searches over the API chosen.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/providers"
	"github.com/hehehai/VoxtMini/internal/settings"
)

func (a *app) chatAPI(pr providers.Preset) {
	c := ui.Current()
	t := curTheme(c)
	d := &a.rmDlg
	if pr.Responses {
		labels := []string{i18n.T("Chat Completions"), i18n.T("Responses")}
		sel := labels[0]
		if d.api == llm.APIResponses {
			sel = labels[1]
		}
		selSig := ui.NewSignal(sel)
		fieldInfo(i18n.T("API"), i18n.T("Some services search the web only through Responses."), func() {
			ui.Select(selSig, labels).Key("rm-api").Label(i18n.T("API")).Style(s.Width(px(t, 320))).OnChange(func() {
				d.api = ""
				if selSig.Get() == labels[1] {
					d.api = llm.APIResponses
				}
				a.bump()
			})
		})
	}
	if !providers.SearchSupported(settings.Provider{ID: pr.ID, API: d.api, Endpoint: d.endpoint}) {
		return
	}
	a.switchRow("rm-search", i18n.T("Search the web when rewriting"),
		i18n.T("Slower, and it may cost more. Transcribe and Translate never search."), &d.search, nil)
}
