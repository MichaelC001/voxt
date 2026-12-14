package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/store"
)

// A level update with the same transcript, or a new ending from the
// recognizer. Include face sizing and the MyGo frame, not just the fade.
func BenchmarkOverlayCaption(b *testing.B) {
	for _, tc := range []struct {
		name, text string
		change     bool
	}{
		{"Short", "Meet at three tomorrow", false},
		{"Long", strings.Repeat("Tomorrow, let's review the meeting notes and send them out. ", 64), false},
		{"Mixed", strings.Repeat("明天我们一起过一下 meeting notes，\n然后发给大家。", 64), false},
		{"Revised", strings.Repeat("明天我们一起过一下 meeting notes，\n然后发给大家。", 32), true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			a := &app{ovRev: ui.NewSignal[uint64](0)}
			a.sess = session.Snapshot{ID: "bench", State: session.Recording, Kind: store.KindTranscribe, Partial: tc.text, Levels: []float64{0}}
			a.overlaySync()
			tt := hudTester(a.overlayView, layout.LiveMaxW+2*layout.Pad, layout.LiveH+2*layout.Pad)
			defer tt.Close()
			tt.Frame()
			tt.Frame()
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				i++
				a.sess.Levels[0] = float64(i%10) / 10
				if tc.change {
					a.sess.Partial = tc.text + strconv.Itoa(i%10)
				}
				a.overlaySync()
				tt.Frame()
			}
		})
	}
}
