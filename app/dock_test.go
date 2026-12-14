package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/settings"
)

const (
	regular   = mygo.ActivationPolicyRegular
	accessory = mygo.ActivationPolicyAccessory
)

// TestShowInDock: the policy follows only its switch, including while
// Settings is open. Changing the menu bar icon never changes the policy.
func TestShowInDock(t *testing.T) {
	dir := testDir(t)
	a, _, tt := newTestAppIn(t, dir)
	var policies []mygo.ActivationPolicy
	a.setPolicy = func(p mygo.ActivationPolicy) { policies = append(policies, p) }
	a.applyDock()
	a.navigate("/settings/general")
	frames(tt)
	if !a.prefs.General.MenuBar || a.prefs.General.ShowInDock {
		t.Fatalf("default icons: %+v", a.prefs.General)
	}
	const note = "Reopen VoxtMini from Finder or Spotlight."
	check := func(menu, dock, keep bool) {
		t.Helper()
		frames(tt)
		g := a.settings.Get().General
		if g.MenuBar != menu || g.ShowInDock != dock || g.CloseToTray != keep {
			t.Fatalf("saved choices: %+v, want menu=%t Dock=%t keep=%t", g, menu, dock, keep)
		}
		if has(tt, note) != (!menu && !dock && keep) {
			t.Fatalf("reopen hint: %q", firstTexts(tt))
		}
	}
	check(true, false, true)
	clickDialogSwitch(t, tt, "Show in the menu bar", func() bool { return !a.prefs.General.MenuBar })
	check(false, false, true)
	if !a.keepsRunning() {
		t.Fatal("closing the window would quit with both icons disabled")
	}
	clickDialogSwitch(t, tt, "Keep running when the window closes", func() bool { return !a.prefs.General.CloseToTray })
	check(false, false, false)
	if a.keepsRunning() {
		t.Fatal("keeps running with the setting off")
	}
	clickDialogSwitch(t, tt, "Keep running when the window closes", func() bool { return a.prefs.General.CloseToTray })
	clickDialogSwitch(t, tt, "Show icon in Dock", func() bool { return a.prefs.General.ShowInDock })
	check(false, true, true)
	clickDialogSwitch(t, tt, "Show in the menu bar", func() bool { return a.prefs.General.MenuBar })
	check(true, true, true)
	clickDialogSwitch(t, tt, "Show in the menu bar", func() bool { return !a.prefs.General.MenuBar })
	clickDialogSwitch(t, tt, "Show icon in Dock", func() bool { return !a.prefs.General.ShowInDock })
	check(false, false, true)
	if !slices.Equal(policies, []mygo.ActivationPolicy{accessory, regular, accessory}) {
		t.Fatalf("policies %v", policies)
	}
	a.quit()
	a.lib.close()

	// An explicit launch comes back with both icons still off.
	b, _, _ := newTestAppIn(t, dir)
	if f := b.settingsForm; f.menuBar || f.showInDock || !f.closeToTray || !b.keepsRunning() {
		t.Fatalf("after relaunch: %+v", b.prefs.General)
	}
}

func TestNoMenuBarShortcutHint(t *testing.T) {
	a, _, tt := newTestApp(t)
	a.updateSettings(func(s *settings.Settings) {
		s.General.MenuBar = false
		s.Features.Transcribe.Hotkeys = nil
	})
	if text := a.shortcutReadiness().text; text != "Add a shortcut to start" {
		t.Errorf("Home: %q", text)
	}
	a.navigate("/transcribe")
	frames(tt)
	if !has(tt, "No shortcut: add one to use this feature.") {
		t.Errorf("Transcribe: %q", firstTexts(tt))
	}
}

func TestKeepRunningWithDock(t *testing.T) {
	a := &app{}
	for _, c := range []struct{ menu, tray, dock, keep bool }{
		{false, false, false, true}, // both off by choice
		{true, false, false, false}, // failed to create the only requested icon
		{true, true, false, true},
		{false, false, true, true},
		{true, false, true, true},
	} {
		a.tray = nil
		if c.tray {
			a.tray = &mygo.Tray{}
		}
		a.prefs.General = settings.General{MenuBar: c.menu, ShowInDock: c.dock, CloseToTray: true}
		if a.keepsRunning() != c.keep {
			t.Errorf("keep running: %+v", c)
		}
		a.quitting = true
		if a.keepsRunning() {
			t.Errorf("keeps running while quitting: %+v", c)
		}
		a.quitting = false
	}
}

// clickDialogSwitch clicks the switch of a settings row: at the row
// title's height (the page scrolled down), from inside the dialog's
// scrollbar (a click on its track would scroll) inwards until on() turns
// true.
func clickDialogSwitch(t *testing.T, tt *ui.Tester, title string, on func() bool) {
	t.Helper()
	frames(tt)                                                           // laid out: the scroll finds its scroller
	tt.Scroll(ui.Point{X: windowWidth / 2, Y: windowHeight / 2}, 0, 400) // the row to the dialog's middle
	frames(tt)
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no %q: %q", title, firstTexts(tt))
	}
	dw, _ := settingsDialogSize(ui.LightTheme(), windowWidth, windowHeight)
	right := (windowWidth + dw) / 2
	for x := right - 16; x > right-120; x -= 4 {
		tt.ClickAt(ui.Point{X: x, Y: r.Y + r.H/2})
		frames(tt)
		if on() {
			return
		}
	}
	t.Fatalf("no switch beside %q at %+v", title, r)
}
