package main

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Exercise the actual layer, including the exit after DialogBase and the
// animated value are gone. The page is white with a small black mark,
// the panel red; sample the two separately without depending on a font.
func TestDialogTransition(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind dialogKind
	}{
		{"form", standardDialog},
		{"palette", paletteDialog},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &app{}
			rev := ui.NewSignal(0)
			open := ui.NewSignal(false)
			clicks := 0
			tt := ui.NewTester(func() {
				ui.ButtonBase().Label("page").AutoFocus().OnClick(func() { clicks++ }).
					Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(255, 255, 255))).
					Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(ui.Rect{X: 14, Y: 14, W: 4, H: 4}, s.RGB(0, 0, 0), 0)
					})
				ui.Dynamic(func() {
					_ = rev.Get()
					a.dialogOverlay("test", open, tc.kind, func(_, panel ui.Element) {
						panel.Label("panel").Style(s.Width(80), s.Height(60), s.Background(s.RGB(255, 0, 0)))
						ui.ButtonBase().Label("inside").AutoFocus().Style(s.Width(10), s.Height(10))
					})
				})
			}, 240, 160)
			defer tt.Close()
			sample := func() (red, white, mark int) {
				img := tt.Image()
				p := img.RGBAAt(120, 80)
				return int(p.R) - int(p.G), int(img.RGBAAt(210, 120).G), int(img.RGBAAt(16, 16).G)
			}
			open.Set(true)
			tt.Frame()
			first, veil, _ := sample()
			initial, _ := tt.Find("panel")
			if first <= 0 || first >= 255 || veil >= 255 || !tt.Focused("inside") {
				t.Fatalf("opening panel=%d background=%d focus=%v", first, veil, tt.Focused("inside"))
			}
			tt.Advance(500 * time.Millisecond)
			full, dim, blurred := sample()
			settled, _ := tt.Find("panel")
			if initial.W >= settled.W || initial.Y <= settled.Y {
				t.Fatalf("expected glide and scale, got %+v to %+v", initial, settled)
			}
			if full != 255 || dim >= veil || blurred == 0 {
				t.Fatalf("open panel=%d background=%d mark=%d", full, dim, blurred)
			}
			rev.Set(1)
			tt.Frame()
			if panel, page, _ := sample(); panel != full || page != dim {
				t.Fatalf("revision replayed entrance or doubled scrim: panel=%d background=%d", panel, page)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Advance(20 * time.Millisecond)
			if open.Peek() || a.dialogs["test"] != nil {
				t.Fatal("dismissal retained live modal")
			}
			if panel, page, _ := sample(); panel <= 0 || panel >= full || page <= dim || page >= 255 {
				t.Fatalf("exit panel=%d background=%d", panel, page)
			}
			tt.ClickAt(ui.Point{X: 120, Y: 80})
			if clicks != 1 {
				t.Fatal("exit blocked the underlying page")
			}
			tt.Advance(250 * time.Millisecond)
			if panel, page, mark := sample(); panel != 0 || page != 255 || mark != 0 {
				t.Fatalf("closed panel=%d page=%d mark=%d", panel, page, mark)
			}
			tt.SetReduceMotion(true)
			open.Set(true)
			tt.Frame()
			if r, ok := tt.Find("panel"); !ok || r != settled {
				t.Fatalf("system Reduce Motion moved the panel to %+v, want %+v", r, settled)
			}
			open.Set(false)
			tt.Advance(250 * time.Millisecond)
			a.prefs.Appearance.ReduceMotion = true
			tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
			open.Set(true)
			tt.Frame()
			if panel, page, mark := sample(); panel != full || page >= dim || mark != 0 {
				t.Fatalf("reduced motion/transparency panel=%d page=%d mark=%d", panel, page, mark)
			}
			tt.ClickAt(ui.Point{X: 16, Y: 16})
			if open.Peek() || clicks != 1 {
				t.Fatal("backdrop did not dismiss exclusively")
			}
		})
	}
}
