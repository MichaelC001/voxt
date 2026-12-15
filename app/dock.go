package main

// The Dock and ⌘Tab follow Show icon in Dock, not the main window or
// the menu bar icon. As in Act, the bundle starts as an agent app
// (LSUIElement): no temporary Dock icon, and LaunchServices won't turn
// a running accessory back into a regular app when the user reopens it.

import (
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/hehehai/VoxtMini/internal/ctlbridge"
)

// startDock sets the initial policy before App.Run.
func (a *app) startDock() {
	a.setPolicy = a.setDockPolicy
	a.applyDock()
}

// Finder and Spotlight launch an agent app inactive. Bring its window
// forward, but leave login items (openWindow), URL triggers and the
// command line bridge in the background.
func focusOnLaunch() {
	if os.Getppid() == 1 && os.Getenv(ctlbridge.BackgroundEnv) != "1" && !mygo.App.WasLaunchedToOpen() && !mygo.App.IsActive() {
		mygo.App.Focus()
	}
}

func (a *app) applyDock() {
	p := mygo.ActivationPolicyAccessory
	if a.prefs.General.ShowInDock {
		p = mygo.ActivationPolicyRegular
	}
	if p == a.policy {
		return
	}
	a.policy = p
	if a.setPolicy != nil {
		a.setPolicy(p)
	}
}

// Switching to accessory can hide windows and take focus from Settings.
// Restore the visible windows and the keyboard, not the recording panels.
func (a *app) setDockPolicy(p mygo.ActivationPolicy) {
	a.dockChange++
	if a.win == nil || p == mygo.ActivationPolicyRegular {
		mygo.App.SetActivationPolicy(p)
		return
	}
	var shown []*mygo.Window
	var key *mygo.Window
	for _, w := range mygo.Windows() {
		if w.IsPanel() || !w.IsVisible() || w.IsMinimized() {
			continue
		}
		shown = append(shown, w)
		if w.IsFocused() {
			key = w
		}
	}
	mygo.App.SetActivationPolicy(p)
	if len(shown) == 0 {
		return
	}
	change := a.dockChange
	restore := func() {
		if a.quitting || change != a.dockChange {
			return
		}
		mygo.App.Show()
		for _, w := range shown {
			if !w.IsDestroyed() && !w.IsMinimized() {
				w.Show()
			}
		}
		if key != nil && !key.IsDestroyed() && !key.IsMinimized() {
			key.Focus()
		}
	}
	restore()
	// AppKit may hide the windows after setActivationPolicy returns.
	time.AfterFunc(300*time.Millisecond, func() {
		a.dispatch(func() {
			if mygo.App.IsHidden() || !a.win.IsVisible() {
				restore()
			}
		})
	})
}

// A restored window can draw before the queued Show or Restore runs.
// MyGo holds frames out of sight; catch up before the first one's layout.
// Tests without a window or its fake resume only by calling windowBack.
func (a *app) syncResumeFrame() {
	if a.resumeFrame == nil {
		return // not mounted yet
	}
	if a.winAway && (a.win != nil || a.winShown != nil) {
		a.resumeFrame.Start()
	} else {
		a.resumeFrame.Stop()
	}
}

// windowAway runs when the main window hides or is minimized:
// what only a shown page needs stops or goes.
func (a *app) windowAway() {
	a.winAway = true
	a.syncResumeFrame()
	a.memWatch.Store(nil)
	a.logsOnScreen.Store(false) // shell.go: new lines redraw nothing
	a.dropIcons()               // appicons.go
}

// Show and Restore can overlap, or the window can hide again before
// this update runs. Refresh once, including the live and relative-time
// bindings rebuilt with the page.
func (a *app) windowBack() {
	if !a.winAway || !a.onScreen() {
		return
	}
	a.winAway = false
	a.syncResumeFrame()
	if a.currentPage() == modelsPath[1:] {
		a.modelsShown() // models_memory.go
	}
	a.bump()
}

// windowShown is whether the main window shows (tests: the fake's).
func (a *app) windowShown() bool {
	if a.winShown != nil {
		return a.winShown()
	}
	return a.win != nil && a.win.IsVisible() && !a.win.IsMinimized()
}
