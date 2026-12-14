package main

// Commands: one registry behind the ⌘K palette, the native menu and the
// window's shortcuts, plus the "?" sheet listing the shortcuts, and
// voxtmini:// deep links. (From AudioSmith.)

import (
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// command is something the user can do from anywhere.
type command struct {
	id      string
	group   string // translated
	title   string // translated
	en      string // English title, so English words find it in any language
	keys    string // shortcut as shown, "⌘1"
	run     func()
	icon    *ui.SVG
	enabled bool
}

// commands lists the commands, in the palette's order.
func (a *app) commands() []command {
	nav := i18n.T("Go to")
	sections := settingsSections()
	cmds := make([]command, 0, len(pages)+len(sections)+16)
	goTo := func(path, group, title, en, keys string, icon icons.Icon) {
		cmds = append(cmds, command{id: "go" + path, group: group, title: title, en: en, keys: keys, icon: icon.Linear, enabled: true, run: func() { a.navigate(path) }})
	}
	for _, p := range pages {
		goTo(p.path, nav, pageTitle(p.path), p.title, pageKeys(p.path), p.icon)
	}
	prefs := i18n.T("Settings")
	goTo("/settings", nav, prefs, "Settings", "⌘,", icons.Settings)
	for _, s := range sections {
		goTo("/settings/"+s.id, prefs, s.title, s.en, "", s.icon)
	}
	add := func(id, group, title, en, keys string, enabled bool, run func()) {
		cmds = append(cmds, command{id: id, group: group, title: title, en: en, keys: keys, icon: icons.Command.Linear, run: run, enabled: enabled})
	}

	view := i18n.T("View")
	add("palette", view, i18n.T("Command palette"), "Command palette", "⌘K", true, a.openPalette)
	add("logs-panel", view, i18n.T("Show or hide the logs panel"), "Show or hide the logs panel", "⇧⌘L", true, a.toggleLogsPanel)
	add("shortcuts", view, i18n.T("Keyboard shortcuts"), "Keyboard shortcuts", "?", true, a.openShortcutSheet)
	add("helper-restart", view, i18n.T("Restart the helper"), "Restart the helper", "", true, a.restartHelper)
	add("check-updates", view, i18n.T("Check for Updates"), "Check for Updates", "", a.upd != nil, a.checkForUpdates)
	add("send-feedback", view, i18n.T("Send Feedback"), "Send Feedback bug report contact support", "", true, a.sendFeedback)
	add("setup-guide", view, i18n.T("Open the setup guide"), "Open the setup guide onboarding", "", true, a.openOnboarding)

	look := i18n.T("Appearance")
	for _, th := range []struct{ id, title, en string }{
		{"system", i18n.T("Theme: follow the system"), "Theme: follow the system"},
		{"light", i18n.T("Theme: light"), "Theme: light"},
		{"dark", i18n.T("Theme: dark"), "Theme: dark"},
	} {
		add("theme/"+th.id, look, th.title, th.en, "", a.prefs.Appearance.Theme != th.id, func() {
			a.updateSettings(func(s *settings.Settings) { s.Appearance.Theme = th.id })
		})
	}
	lang := i18n.T("Language")
	for _, tag := range append([]string{""}, i18n.Supported()...) {
		title := i18n.T("Follow the system language")
		if tag != "" {
			title = i18n.Name(tag)
		}
		add("lang/"+tag, lang, title, "Language "+tag, "", a.prefs.General.Language != tag, func() {
			a.updateSettings(func(s *settings.Settings) { s.General.Language = tag })
		})
	}
	return cmds
}

// Filter the fresh registry in place. Opening the palette needs no search text.
func (a *app) paletteItems() []command {
	words := strings.Fields(strings.ToLower(a.paletteQuery))
	return slices.DeleteFunc(a.commands(), func(cmd command) bool {
		if !cmd.enabled || len(words) == 0 {
			return !cmd.enabled
		}
		hay := strings.ToLower(cmd.title + " " + cmd.group + " " + cmd.en + " " + cmd.id)
		for _, w := range words {
			if !strings.Contains(hay, w) {
				return true
			}
		}
		return false
	})
}

func (a *app) openPalette() {
	if !a.paletteOpen {
		a.paletteOpen, a.paletteQuery, a.paletteSel = true, "", 0
		a.bump()
	}
}

// runCommand closes the overlays and runs cmd.
func (a *app) runCommand(cmd command) {
	a.paletteOpen, a.sheetOpen = false, false
	a.bump()
	cmd.run()
}

// shortcuts handles the window's keys. Each opens rather than toggles
// what the native menu's items also open, so a key that reaches both
// does the same thing once.
func (a *app) shortcuts() {
	// An accessory has no visible application menu. Keep Quit available
	// even when there is no menu bar icon either.
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() {
		if a.win != nil {
			mygo.App.Quit()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, a.openPalette)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.navigate("/settings") })
	for i, path := range shortcutPages {
		ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.navigate(path) })
	}
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyL, a.toggleLogsPanel)
	ui.Shortcut(ui.Shift, ui.KeySlash, a.openShortcutSheet)
}

func (a *app) toggleLogsPanel() {
	a.logsPanel = !a.logsPanel
	a.bump()
}

func (a *app) openShortcutSheet() {
	a.sheetOpen = true
	a.bump()
}

// buildMenu sets the native menu bar in the current language; the
// language switch calls it again. Items with shortcuts open what the
// window's own shortcuts open (see shortcuts).
func (a *app) buildMenu() {
	if !a.hasMenu {
		return
	}
	a.menuLocale = i18n.Locale()
	act := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.post(fn) }
	}
	goItems := []*mygo.MenuItem{}
	for gi, g := range navGroups {
		if gi > 0 {
			goItems = append(goItems, mygo.Separator())
		}
		for _, p := range g.pages {
			acc := ""
			if k := pageKeys(p.path); k != "" {
				acc = "CmdOrCtrl+" + k[len("⌘"):]
			}
			goItems = append(goItems, &mygo.MenuItem{Label: pageTitle(p.path), Accelerator: acc, Click: act(func() { a.navigate(p.path) })})
		}
	}
	// Check for Updates… goes after About (updates.go).
	appItems := append([]*mygo.MenuItem{{Role: mygo.RoleAbout, Label: i18n.T("About VoxtMini")}}, a.updateMenuItems(act)...)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "VoxtMini", Submenu: append(appItems,
			mygo.Separator(),
			&mygo.MenuItem{Label: i18n.T("Settings"), Accelerator: "CmdOrCtrl+,", Click: act(func() { a.navigate("/settings") })},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleServices, Label: i18n.T("Services")},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleHide, Label: i18n.T("Hide VoxtMini")},
			&mygo.MenuItem{Role: mygo.RoleHideOthers, Label: i18n.T("Hide Others")},
			&mygo.MenuItem{Role: mygo.RoleUnhide, Label: i18n.T("Show All")},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleQuit, Label: i18n.T("Quit VoxtMini")},
		)},
		{Label: i18n.T("Edit"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo, Label: i18n.T("Undo")},
			{Role: mygo.RoleRedo, Label: i18n.T("Redo")},
			mygo.Separator(),
			{Role: mygo.RoleCut, Label: i18n.T("Cut")},
			{Role: mygo.RoleCopy, Label: i18n.T("Copy")},
			{Role: mygo.RolePaste, Label: i18n.T("Paste")},
			{Role: mygo.RoleSelectAll, Label: i18n.T("Select All")},
		}},
		{Label: i18n.T("View"), Submenu: []*mygo.MenuItem{
			{Label: i18n.T("Command palette"), Accelerator: "CmdOrCtrl+K", Click: act(a.openPalette)},
			{Label: i18n.T("Show or hide the logs panel"), Click: act(func() { a.logsPanel = !a.logsPanel })},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen, Label: i18n.T("Enter Full Screen")},
		}},
		{Label: i18n.T("Go"), Submenu: append(goItems,
			mygo.Separator(),
			&mygo.MenuItem{Label: i18n.T("Settings"), Click: act(func() { a.navigate("/settings") })},
		)},
		{Label: i18n.T("Window"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize, Label: i18n.T("Minimize")},
			{Role: mygo.RoleZoom, Label: i18n.T("Zoom")},
			mygo.Separator(),
			{Role: mygo.RoleFront, Label: i18n.T("Bring All to Front")},
		}},
		{Label: i18n.T("Help"), Submenu: []*mygo.MenuItem{
			{Label: i18n.T("Keyboard shortcuts"), Click: act(func() { a.sheetOpen = true })},
			{Label: i18n.T("Logs"), Click: act(func() { a.navigate("/logs") })},
			mygo.Separator(),
			{Label: i18n.T("Send Feedback"), Click: act(a.sendFeedback)},
		}},
	}))
}

// openURL follows a voxtmini:// deep link: voxtmini://history,
// voxtmini://settings/audio, voxtmini:///home, voxtmini://models/network,
// voxtmini://models/remote. Router paths in notifications go through it
// too, and voxtnew:// links saved before 0.1.0-beta.3 (notifications,
// announcements); macOS no longer sends those to VoxtMini (identity.go).
func (a *app) openURL(raw string) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "" && !strings.EqualFold(u.Scheme, "voxtmini") && !strings.EqualFold(u.Scheme, "voxtnew")) {
		a.toast(i18n.T("Unknown link: %s", raw))
		return
	}
	path := u.Path
	if u.Scheme != "" && u.Host != "" {
		path = "/" + u.Host + u.Path
	}
	path = "/" + strings.Trim(path, "/")
	if path == "/trigger" || strings.HasPrefix(path, "/trigger/") {
		a.handleTriggerURL(raw)
		return
	}
	if to, ok := movedPaths[path]; ok {
		path = to
	}
	switch sec := section(path); {
	case path == networkPath: // the Models page's Network dialog (models_network.go)
		a.navigate(modelsPath)
		a.openNetwork()
	case path == remotePath || strings.HasPrefix(path, modelsPath+"/"): // a tab or filter of the Models page (modelsRoute)
		if _, ok := a.modelsRoute(path); !ok {
			a.toast(i18n.T("Unknown link: %s", raw))
			return
		}
		a.navigate(modelsPath)
	case slices.ContainsFunc(pages, func(p navPage) bool { return p.path == sec }): // every sidebar page
		a.navigate(sec)
	case sec == "/settings":
		if path == "/settings" {
			path = "/settings/" + a.lastSettings
		}
		a.navigate(path)
	default:
		a.toast(i18n.T("Unknown link: %s", raw))
	}
}
