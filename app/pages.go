package main

// The pages of the sidebar: Home (home_page.go), History
// (history_page.go), Transcribe, Translate and Rewrite
// (feature_page.go), App enhancement (appenhance_page.go), Models
// (models_page.go), Dictionary (dictionary_page.go) and Logs
// (shell_logs.go). Permissions is a section of the settings dialog
// (permissions.go).

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// pages builds the page the router shows.
func (a *app) pages() {
	a.router.View(func(r *ui.Route) {
		a.fades.page.route(r, &a.fades.pageTab)
		for _, p := range pages {
			if r.Match(p.path) {
				r.Title(pageTitle(p.path))
				a.page(p)
				return
			}
		}
		r.Title(i18n.T("Not found"))
		a.notFoundPage(r.Path())
	}).Style(style.Grow(1), style.MinHeight(0))
}

// pageShown runs when the router goes to path: pages that read something
// when they show start it here.
func (a *app) pageShown(path string) {
	if path != modelsPath {
		a.memWatch.Store(nil)
	}
	a.closePrompts()         // feature_prompts.go: what was typed is kept, the page read-only again
	a.forgetScrolls("page/") // a page shown anew starts at its top
	if path != "/app-enhancement" {
		a.dropIcons() // appicons.go: no list shows them now
	}
	switch path {
	case "/home":
		a.hm.tryOn = false // a new visit (homeShowsTry)
		a.loadHome()       // home_page.go
	case "/history":
		a.historyShown() // history_page.go
	case "/app-enhancement":
		a.aeShown() // appenhance_page.go
	case "/dictionary":
		a.dictShown() // dictionary_page.go
	case modelsPath:
		a.modelsShown()  // models_memory.go
		a.refreshApple() // apple_link.go
	}
}

// page builds one page of the sidebar.
func (a *app) page(p navPage) {
	switch p.path {
	case "/home":
		a.homePage() // home_page.go
		return
	case "/logs":
		a.logsPage()
		return
	case modelsPath:
		a.modelsPage() // models_view.go
		return
	case "/transcribe":
		a.transcribePage() // feature_page.go
		return
	case "/translate":
		a.translatePage() // feature_page.go
		return
	case "/rewrite":
		a.rewritePage() // feature_page.go
		return
	case "/history":
		a.historyPage() // history_page.go
		return
	case "/app-enhancement":
		a.appEnhancementPage() // appenhance_page.go
		return
	case "/dictionary":
		a.dictionaryPage() // dictionary_page.go
		return
	}
	pageHeader(pageTitle(p.path), nil)
	emptyState(p.icon, pageTitle(p.path), "", nil)
}

func (a *app) notFoundPage(path string) {
	pageHeader(i18n.T("Not found"), nil)
	emptyState(icons.Magnifer, i18n.T("There is no page at %s.", path), "", func() {
		uiButton(i18n.T("Go to Home")).Key("go-home").OnClick(func() {
			a.navigate("/home")
		})
	})
}
