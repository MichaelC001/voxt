package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPageFades(t *testing.T) {
	a, _, tt := newTestApp(t)
	a.animateInTests = true
	frames(tt)
	f := &a.fades
	if f.page.opacity.Peek() != 1 {
		t.Fatal("the initial view should appear immediately")
	}
	// Push twice before the first navigation settles. A revision while
	// fading should continue the same animation, not start over.
	a.navigate("/translate")
	tt.Frame()
	a.navigate("/history")
	tt.Frame()
	alpha := f.page.opacity.Peek()
	a.bump()
	tt.Frame()
	if now := f.page.opacity.Peek(); alpha <= 0 || now <= alpha || now >= 1 || f.pageTab.opacity.Peek() != 1 {
		t.Fatalf("history entrance: %g -> %g, tab %g", alpha, now, f.pageTab.opacity.Peek())
	}
	if err := tt.Click("Search the history"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(160 * time.Millisecond)
	if f.page.opacity.Peek() != 1 || !tt.Focused("Search the history") {
		t.Fatal("settling the page should leave focus in the field")
	}
	clickSegment(t, tt, "Feature", 1, 3)
	clickSegment(t, tt, "Feature", 2, 3)
	if f.page.opacity.Peek() != 1 || f.pageTab.opacity.Peek() >= 1 || !tt.HasText("No rewrites yet") {
		t.Fatal("only the history list should fade when switching tabs")
	}
	if _, ok := tt.Find("Set up Translate"); ok {
		t.Fatal("previous tab still present")
	}
	tt.Advance(160 * time.Millisecond)
	a.navigate("/history")
	tt.Frame()
	if f.page.opacity.Peek() != 1 || f.pageTab.opacity.Peek() != 1 {
		t.Fatal("navigation to the same view replayed its transition")
	}
}

func TestPageFadesSettingsAndReduceMotion(t *testing.T) {
	a, _, tt := newTestApp(t)
	a.animateInTests = true
	frames(tt)
	a.navigate("/settings/general")
	tt.Frame()
	f := &a.fades
	if f.settings.opacity.Peek() != 1 {
		t.Fatal("double entrance on opening settings")
	}
	tt.Advance(400 * time.Millisecond) // finish the dialog's own entrance
	a.navigate("/settings/overlay")
	tt.Frame()
	if f.settings.opacity.Peek() >= 1 || f.settingsTab.opacity.Peek() != 1 {
		t.Fatal("only the settings section should fade on navigation")
	}
	tt.Advance(180 * time.Millisecond)
	clickSegment(t, tt, "Preview state", 2, 4)
	if f.settings.opacity.Peek() != 1 || f.settingsTab.opacity.Peek() >= 1 {
		t.Fatal("only the preview should fade on changing state")
	}
	a.prefs.Appearance.ReduceMotion = true
	a.bump()
	tt.Frame()
	if f.settingsTab.opacity.Peek() != 1 {
		t.Fatal("Reduce motion did not end a running fade")
	}
	a.navigate("/settings/privacy")
	tt.Frame()
	a.navigate("/models/language")
	tt.Frame()
	a.navigate("/models/speech")
	tt.Frame()
	if f.settings.opacity.Peek() != 1 || f.page.opacity.Peek() != 1 || f.pageTab.opacity.Peek() != 1 {
		t.Fatal("navigation animated with Reduce motion")
	}
}

func TestPageFadesSystemReduceMotion(t *testing.T) {
	var f pageFades
	var tab *ui.Signal[string]
	tt := ui.NewTesterWith(func() {
		f.mount()
		tab = ui.NewSignal("one")
		ui.Dynamic(func() { ui.Box().Style(f.pageTab.show(tab.Get())) })
	}, 200, 100, ui.TesterOptions{ReduceMotion: true})
	defer tt.Close()
	tab.Set("two")
	tt.Frame()
	if f.pageTab.opacity.Peek() != 1 {
		t.Fatal("tab animated despite system Reduce Motion")
	}
}
