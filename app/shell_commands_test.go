package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/settings"
)

func BenchmarkPaletteItems(b *testing.B) {
	a := &app{prefs: settings.Defaults()}
	for _, query := range []string{"", "settings device"} {
		b.Run(query, func(b *testing.B) {
			a.paletteQuery = query
			for b.Loop() {
				a.paletteItems()
			}
		})
	}
}

func TestPaletteSelection(t *testing.T) {
	a, _, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyK)
	frames(tt)
	tt.Key(0, ui.KeyUp)
	frames(tt)
	if got, want := a.paletteSel, len(a.paletteItems())-1; got != want {
		t.Fatalf("Up selected %d, want %d", got, want)
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	frames(tt)
	if a.paletteSel != 1 {
		t.Fatalf("Down selected %d, want 1", a.paletteSel)
	}
	tt.Type("settings DEVICE")
	frames(tt)
	if a.paletteSel != 0 {
		t.Fatalf("filter selected %d, want 0", a.paletteSel)
	}
	tt.Key(0, ui.KeyEnter)
	frames(tt)
	if got := a.shownPath(); got != "/settings/audio" {
		t.Fatalf("opened %q", got)
	}
}
