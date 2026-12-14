package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
)

// As in the rail, opening the popover rebuilds the anchor; unrelated
// revisions while it's open shouldn't make it grow into place again.
func TestNoticePopupMotion(t *testing.T) {
	a := &app{win: new(mygo.Window), rev: ui.NewSignal[uint64](0)}
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = a.rev.Get()
			a.noticePopover(ui.Button("Bell").OnClick(func() {
				a.noticesOpen = true
				a.bump()
			}))
		})
	}, 420, 240)
	defer tt.Close()
	if err := tt.Click("Bell"); err != nil {
		t.Fatal(err)
	}
	label := i18n.T("Settings")
	tt.Frame()
	start, ok := tt.Find(label)
	tt.Advance(250 * time.Millisecond)
	end, shown := tt.Find(label)
	if !ok || !shown || start.W >= end.W || start.Y >= end.Y {
		t.Fatalf("expected the notice panel to grow and drop from its anchor: %v → %v", start, end)
	}
	a.bump()
	tt.Frame()
	if r, ok := tt.Find(label); !ok || r != end {
		t.Fatalf("revision replayed the entrance: %v → %v", end, r)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find(label); ok || !tt.FrameRequested() {
		t.Fatal("Escape should leave only the fading, non-interactive panel")
	}
	tt.Advance(250 * time.Millisecond)
	if tt.FrameRequested() {
		t.Fatal("popup kept animating after closing")
	}
}

func TestMoreMenuMotion(t *testing.T) {
	for _, mode := range []string{"normal", "headless", "app-reduced", "system-reduced"} {
		t.Run(mode, func(t *testing.T) {
			a := &app{}
			if mode != "headless" {
				a.win = new(mygo.Window)
			}
			a.prefs.Appearance.ReduceMotion = mode == "app-reduced"
			tt := ui.NewTester(func() {
				a.moreMenu("More", func(m *ui.Menu) { m.Item("Action") })
			}, 300, 200)
			defer tt.Close()
			tt.SetSystemMenus(false)
			tt.SetReduceMotion(mode == "system-reduced")
			if err := tt.Click("More"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			start, ok := tt.Find("Action")
			tt.Advance(250 * time.Millisecond)
			end, shown := tt.Find("Action")
			if !ok || !shown || (start != end) != (mode == "normal") {
				t.Fatalf("unexpected menu movement: %v → %v", start, end)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			fade := mode == "normal" || mode == "system-reduced"
			if _, ok := tt.Find("Action"); ok || tt.FrameRequested() != fade {
				t.Fatalf("Escape: active item %v, animating %v; want exit fade %v", ok, tt.FrameRequested(), fade)
			}
		})
	}
}
