package main

import (
	"github.com/hehehai/VoxtMini/internal/settings"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/store"
)

// The old search and fade in rune indices. Include fractional, zero and
// even decreasing advances (shaping the next rune can change a glyph).
func TestFadeSpansEquivalent(t *testing.T) {
	measure := func(text string) float32 {
		var w float32
		for _, r := range text {
			switch r {
			case '\u200d', '\u0301':
			case '\ufe0f':
				w -= 1
			case ' ':
				w += 3.5
			default:
				w += 7.25
			}
		}
		return w
	}
	for _, text := range []string{"", "x", "A V e\u0301", "👩‍💻 ✨️ 𠮷野家", "a\xff\x80b", strings.Repeat("你好 世界! ", 16)} {
		r := []rune(text)
		prefix := func(i int) float32 { return measure(string(r[:i])) }
		for off := float32(0); off <= prefix(len(r))+1; off += 0.75 {
			shown, at, spans := fadeSpans(text, off, measure)
			lo := sort.Search(len(r), func(i int) bool { return prefix(i+1) > off })
			if shown != string(r[lo:]) || at != prefix(lo) {
				t.Fatalf("%q off %v: got %q at %v, want %q at %v", text, off, shown, at, string(r[lo:]), prefix(lo))
			}
			check := func(want string, color style.Color) {
				t.Helper()
				if len(spans) == 0 || spans[0].Text != want || style.Resolve(spans[0].Style).TextColor() != color {
					t.Fatalf("%q off %v: want %q in %v, got %+v", text, off, want, color, spans)
				}
				spans = spans[1:]
			}
			i := lo
			for ; i < len(r) && prefix(i)-off < layout.FadeW; i++ {
				mid := max(0, (prefix(i)-off+(prefix(i+1)-off))/2)
				a := min(mid/layout.FadeW, 1)
				check(string(r[i]), style.RGBA(255, 255, 255, ovLiveAlpha*(0.1+0.9*a)))
			}
			if i < len(r) {
				check(string(r[i:]), ovLiveColor)
			}
			if len(spans) != 0 {
				t.Fatalf("extra runs: %+v", spans)
			}
		}
	}
}

func TestOverlayCaption(t *testing.T) {
	a := &app{ovRev: ui.NewSignal[uint64](0)}
	a.sess = session.Snapshot{ID: "one", Kind: store.KindTranscribe, State: session.Recording,
		Partial: strings.Repeat("Tomorrow, let's review the notes. ", 25) + "\n\t明天\u3000见"}
	a.overlaySync()
	tt := hudTester(a.overlayView, layout.LiveMaxW+2*layout.Pad, layout.LiveH+2*layout.Pad)
	defer tt.Close()
	tt.Frame()
	c := &a.ov.caption
	if !c.measured || c.text != liveLineText(a.sess) || c.shown == c.text || !strings.HasSuffix(c.shown, "明天 见") {
		t.Fatalf("caption %q, shown %q", c.text, c.shown)
	}
	for _, label := range []string{c.text, c.shown} {
		if _, found := tt.Find(label); !found {
			t.Fatalf("missing label %q", label)
		}
	}
	first := &c.spans[0]
	a.sess.Partial = strings.Clone(a.sess.Partial)
	for range 3 {
		a.overlaySync()
		tt.Frame()
		if first != &c.spans[0] {
			t.Fatal("rebuilt the same caption")
		}
	}
	c.fit(c.size.w + 10)
	if c.shown != c.text || c.at != 5 || len(c.spans) != 1 {
		t.Fatal("did not recenter at the new width")
	}
	a.sess.State, a.sess.Draft = session.Composing, "new draft"
	a.overlaySync()
	tt.Frame()
	if c.shown != "new draft" || len(a.ov.textW) != 0 {
		t.Fatal("stale caption or revisions retained in the size map")
	}
	first = &c.spans[0]
	a.sess.ID = "two"
	a.overlaySync()
	tt.Frame()
	if c.id != a.sess.ID || &c.spans[0] == first {
		t.Fatal("new session inherited the old layout")
	}
	a.prefs.Overlay.HideLiveText = true
	a.overlayRestyle()
	tt.Frame()
	if c.raw != "" || c.text != "" || c.spans != nil {
		t.Fatal("hidden text retained")
	}
	a.prefs.Overlay.HideLiveText = false
	a.overlayRestyle()
	tt.Frame()
	if c.shown != "new draft" {
		t.Fatal("caption did not return")
	}
	a.sess.State = session.Done
	a.overlaySync()
	tt.Frame()
	if c.raw != "" || c.text != "" || c.spans != nil {
		t.Fatal("closed pill retained text")
	}
}

// Growing ASR and LLM text glides smoothly left across frames without
// teleporting or jumping back; switching from ASR Partial to LLM Draft
// snaps cleanly to the new draft instead of flying across empty space.
func TestOverlayLiveCaptionSmoothScroll(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	a := &app{ovRev: ui.NewSignal[uint64](0), moveHook: true, clock: func() time.Time { return now }}
	a.prefs.Overlay = settings.Defaults().Overlay
	a.sess = session.Snapshot{ID: "glide", Kind: store.KindTranscribe, State: session.Recording,
		Partial: strings.Repeat("Tomorrow let's review the notes. ", 12)}
	a.overlaySync()
	tt := hudTester(a.overlayView, layout.LiveMaxW+2*layout.Pad, layout.LiveH+2*layout.Pad)
	defer tt.Close()
	tt.Frame()

	c := &a.ov.caption
	startX := c.scroll.Now()
	if startX >= 0 || c.scroll.Moving() {
		t.Fatalf("initial overflowing caption: pos %v moving %v", startX, c.scroll.Moving())
	}

	// Appending more speech starts a smooth leftward scroll.
	a.sess.Partial += "And send the summary to the team right after lunch."
	a.overlaySync()
	targetX := c.scroll.Target()
	if !c.scroll.Moving() || targetX >= startX-20 {
		t.Fatalf("append did not start smooth scroll: start %v target %v moving %v", startX, targetX, c.scroll.Moving())
	}
	prev := startX
	moved := 0
	for i := 1; i <= 30; i++ {
		now = now.Add(16 * time.Millisecond)
		tt.Frame()
		cur := c.scroll.Now()
		if cur > prev || cur < targetX {
			t.Fatalf("frame %d: pos %v jumped outside [%v, %v]", i, cur, targetX, prev)
		}
		if cur < prev {
			moved++
		}
		prev = cur
		if !c.scroll.Moving() {
			break
		}
	}
	if moved < 4 || c.scroll.Moving() || c.scroll.Now() != targetX {
		t.Fatalf("scroll did not glide cleanly: moved %d moving %v at %v want %v", moved, c.scroll.Moving(), c.scroll.Now(), targetX)
	}

	// Growing medium text widens the pill box: the text must keep its
	// screen-centre X on frame 0 and glide smoothly instead of jumping.
	a.sess = session.Snapshot{ID: "widen", Kind: store.KindTranscribe, State: session.Recording,
		Partial: "Meet at three tomorrow"}
	a.overlaySync()
	tt.Frame()
	oldBoxW := c.boxW
	oldScreenX := -float64(oldBoxW)/2 + c.scroll.Now()
	a.sess.Partial = "Meet at three tomorrow afternoon with the whole team"
	a.overlaySync()
	if c.boxW <= oldBoxW {
		t.Fatalf("expected pill box to widen: %v -> %v", oldBoxW, c.boxW)
	}
	newScreenX := -float64(c.boxW)/2 + c.scroll.Now()
	if diff := newScreenX - oldScreenX; diff < -0.5 || diff > 0.5 {
		t.Fatalf("widening jumped text screen X: %v -> %v (diff %v)", oldScreenX, newScreenX, diff)
	}
	if !c.scroll.Moving() {
		t.Fatal("widening did not start smooth text glide")
	}

	// Switching from Partial to LLM Draft snaps cleanly instead of gliding
	// from far negative scroll across to a short centered draft.
	a.sess.State, a.sess.Draft = session.Composing, "明天见"
	a.overlaySync()
	if c.scroll.Moving() || c.scroll.Now() <= 0 {
		t.Fatalf("draft switch should snap centered: pos %v moving %v", c.scroll.Now(), c.scroll.Moving())
	}

	// Streaming more LLM draft tokens glides smoothly once overflowing.
	a.sess.Draft = strings.Repeat("这是大语言模型流式输出的整理结果，", 10)
	a.overlaySync()
	now = now.Add(time.Second)
	tt.Frame()
	d0 := c.scroll.Now()
	a.sess.Draft += "继续流式输出更多内容以触发平滑滚动。"
	a.overlaySync()
	if !c.scroll.Moving() || c.scroll.Target() >= d0-20 {
		t.Fatalf("draft append did not glide: start %v target %v moving %v", d0, c.scroll.Target(), c.scroll.Moving())
	}
}
