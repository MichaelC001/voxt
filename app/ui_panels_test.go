package main

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestDrawerMotion(t *testing.T) {
	for _, left := range []bool{false, true} {
		a := &app{}
		open := ui.NewSignal(false)
		rev := ui.NewSignal(0)
		st := ui.NewScrollState()
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(255, 255, 255)))
			ui.Dynamic(func() {
				_ = rev.Get()
				if open.Get() {
					a.sidePanel("test", 90, false, left, "Drawer", st, func() { open.Set(false) }, func() { ui.Text("Panel") })
				}
			})
		}, 300, 220)
		defer tt.Close()
		open.Set(true)
		tt.Frame()
		first, ok := tt.Find("Drawer")
		tt.Advance(500 * time.Millisecond)
		last, shown := tt.Find("Drawer")
		if !ok || !shown || first.X == last.X || (first.X < last.X) != left {
			t.Fatalf("drawer left=%v: %v → %v", left, first, last)
		}
		dim := tt.Image().RGBAAt(150, 150).R
		rev.Set(1)
		tt.Frame()
		if x, _ := tt.Find("Drawer"); x != last || dim == 255 || tt.Image().RGBAAt(150, 150).R != dim {
			t.Fatal("revision replayed drawer or veil")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(20 * time.Millisecond)
		if _, ok := tt.Find("Drawer"); ok || open.Peek() || !tt.FrameRequested() {
			t.Fatal("drawer did not dismiss into its exit transition")
		}
		tt.Advance(250 * time.Millisecond)
		if tt.Image().RGBAAt(150, 150).R != 255 {
			t.Fatal("veil remained after dismissal")
		}
	}
}
