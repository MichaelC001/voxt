package main

// The menu bar icon (AudioSmith's dictation tray, for
// VoxtMini): Start transcribing, Paste the last result, the last three
// results (a click copies one), the Microphone submenu (tray_mic.go),
// Open VoxtMini, Settings, Quit. With
// Settings → General → "Keep running when the window closes", closing
// the window hides it, so the shortcuts keep working; opening VoxtMini
// again brings it back. Start transcribing records for the app in
// front (as the shortcut does) and turns into Stop while a session runs;
// the icon (Voxt's microphone) shows a recording dot meanwhile.

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/hehehai/VoxtMini/internal/deliver"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/trayicon"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// trayState is the menu bar icon.
type trayState struct {
	tray     *mygo.Tray
	trayLive bool     // the icon shows the recording one
	quitting bool     // Quit was chosen: closing the window must not hide it
	recent   []string // the last results, newest first (trayRecentN at most)
	// copyText puts text on the clipboard (mygo.Clipboard); tests record.
	copyText func(string) error
	// The Dock (dock.go): the activation policy set last; tests record
	// the policies set (setPolicy) and say whether the window shows
	// (winShown).
	dockChange uint64
	policy     mygo.ActivationPolicy
	setPolicy  func(mygo.ActivationPolicy)
	winShown   func() bool
}

// trayRecentN is how many results the menu lists (each as wide as
// uitext.TrayRecentWidth); trayTipRunes how much of one the tooltip shows.
const (
	trayRecentN  = 3
	trayTipRunes = 400
)

// openTray makes the menu bar icon when the settings want one; it runs in
// App.WhenReady.
func (a *app) openTray() { a.applyTray() }

// applyTray shows or removes the icon as Settings → General says.
func (a *app) applyTray() {
	if !a.hasMenu {
		return
	}
	if !a.prefs.General.MenuBar {
		a.closeTray()
		return
	}
	if a.tray != nil {
		return
	}
	live := a.sess.State.Live()
	// Voxt's microphone, a 36 px template image MyGo shows 18 pt tall
	// (Voxt: 18×18 pt, template); while recording it has a dot.
	t, err := mygo.NewTray(mygo.TrayOptions{Icon: trayicon.Icon(live), IconIsTemplate: true, ToolTip: "VoxtMini"})
	if err != nil {
		a.toast(i18n.T("The menu bar icon could not be made: %v", err))
		if !a.prefs.General.ShowInDock && a.winAway {
			a.showMainWindow()
		}
		return
	}
	a.tray, a.trayLive = t, live
	a.buildTrayMenu()
	// Home may already have read the menu's results at startup.
	if !a.hm.loading && (!a.hm.read || a.hm.stale || a.hm.err != "") {
		a.loadHome()
	}
}

func (a *app) closeTray() {
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}

// trayTip is a result as its item's tooltip shows it: whole, unless very
// long.
func trayTip(text string) string {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > trayTipRunes {
		return strings.TrimSpace(string(r[:trayTipRunes])) + "…"
	}
	return text
}

// buildTrayMenu builds the icon's menu in the current language, and
// shows the recording icon while a session runs.
func (a *app) buildTrayMenu() {
	if a.tray == nil {
		return
	}
	if live := a.sess.State.Live(); live != a.trayLive {
		if a.tray.SetIcon(trayicon.Icon(live), true) == nil {
			a.trayLive = live
		}
	}
	a.tray.SetMenu(mygo.NewMenu(a.trayItems()))
}

// trayItems are the menu's items.
func (a *app) trayItems() []*mygo.MenuItem {
	act := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.post(fn) }
	}
	f := a.prefs.Features
	start := i18n.T("Start transcribing")
	if a.sess.State.Live() {
		start = i18n.T("Stop transcribing")
	}
	if len(f.Transcribe.Hotkeys) > 0 {
		start += "    " + uitext.HotkeyGlyphs(f.Transcribe.Hotkeys[0].Keys)
	}
	items := []*mygo.MenuItem{
		{Label: start, Click: act(a.toggleTranscribe)},
		{Label: i18n.T("Paste the last result") + "    " + uitext.HotkeyGlyphs(f.PasteLast.Keys), Click: act(func() { a.pasteLast(a.front) })},
	}
	if len(a.recent) > 0 {
		items = append(items, mygo.Separator(), &mygo.MenuItem{Label: i18n.T("Recent results"), Disabled: true})
		for _, text := range a.recent {
			items = append(items, &mygo.MenuItem{Label: uitext.TrayLabel(text), ToolTip: trayTip(text), Click: act(func() { a.copyRecent(text) })})
		}
	}
	items = append(items,
		mygo.Separator(),
		a.trayMicItem(act), // tray_mic.go
		&mygo.MenuItem{Label: i18n.T("Open VoxtMini"), Click: act(a.showMainWindow)},
		&mygo.MenuItem{Label: i18n.T("Settings"), Click: act(func() { a.showMainWindow(); a.navigate("/settings") })},
	)
	items = append(items, a.updateMenuItems(act)...) // updates.go
	items = append(items, &mygo.MenuItem{Label: i18n.T("Send Feedback"), Click: act(a.sendFeedback)})
	return append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: i18n.T("Quit VoxtMini"), Click: act(func() { a.quitting = true; mygo.App.Quit() })},
	)
}

// copyRecent copies a recent result (the menu bar).
func (a *app) copyRecent(text string) {
	cp := a.copyText
	if cp == nil {
		cp = func(s string) error { return mygo.Clipboard.Write(transfer.TextData(s)) }
	}
	if err := cp(deliver.Sanitize(text)); err != nil {
		a.toast(i18n.T("Could not copy: %v", err))
	}
}

// showMainWindow also handles Finder and Spotlight reopening a running
// app. The window may be minimized or behind another app, not just hidden.
func (a *app) showMainWindow() {
	if a.win == nil || a.quitting {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	mygo.App.Show()
	a.win.Show()
	mygo.App.Focus()
}

// With both icons deliberately off, Finder can still bring the window
// back. Do not silently hide it if the only requested icon failed.
func (a *app) keepsRunning() bool {
	g := a.prefs.General
	return g.CloseToTray && !a.quitting && (!g.MenuBar || a.tray != nil || g.ShowInDock)
}

// connectWindowLife hides or quits on close and refreshes permissions
// whenever VoxtMini comes to the front.
func (a *app) connectWindowLife() {
	if a.win == nil {
		return
	}
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.keepsRunning() {
			e.PreventDefault()
			a.dockChange++ // cancel any pending focus restoration
			a.win.Hide()
		}
	})
	a.win.OnClosed(func() { mygo.App.Quit() })
	// Mark it away immediately, before queued updates run. A covered or
	// unfocused window still counts as shown. Only resuming needs a redraw.
	a.win.OnHide(a.windowAway)
	a.win.OnMinimize(a.windowAway)
	resume := func() { a.dispatch(a.windowBack) }
	a.win.OnShow(resume)
	a.win.OnRestore(resume)
	mygo.App.OnActivate(func(bool) { a.post(a.showMainWindow) })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.OnDidBecomeActive(func() {
		a.post(a.recheckPermissions)
		a.post(a.familyActivated) // family.go: the family's files again (notifications are hints)
	})
}
