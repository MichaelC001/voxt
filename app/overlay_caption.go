package main

// The overlay pill's live caption (overlay_face.go): single-pass glyph
// offset caching, smooth horizontal gliding across streaming ASR/LLM
// updates, and left-edge alpha fading over layout.FadeW.

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// liveSource distinguishes where the pill's line came from so switching
// from ASR partial to an LLM draft snaps cleanly instead of gliding across.
type liveSource uint8

const (
	liveNone liveSource = iota
	livePartial
	liveDraft
	liveSelection
	liveHint
)

// One caption per visible pill. Level updates and motion frames reuse the
// normalized line, its single-pass glyph offsets and its smooth scroll
// state (data only, never elements).
type liveCaption struct {
	id, raw, text string
	source        liveSource
	size          ovMeasured
	measured      bool
	// offsets and prefix hold byte offsets and cumulative X positions for
	// each rune (len = runeCount+1) from one ShapeRichText layout.
	offsets []int
	prefix  []float32
	scroll  layout.Scroll
	hasPos  bool
	boxW    float32
	at      float32
	renderX float32
	hasSpan bool
	shown   string
	spans   []ui.Span
}

func (c *liveCaption) measure() bool {
	if c.measured || c.text == "" {
		return false
	}
	if !utf8.ValidString(c.text) {
		c.text = string([]rune(c.text))
	}
	sp := liveTextKey(c.text).span()
	l := ui.ShapeRichText([]ui.Span{sp}, sp.Style, 0)
	c.size, c.measured = ovMeasured{l.Width, l.Height}, true
	c.buildOffsets(l)
	return true
}

func (c *liveCaption) buildOffsets(l interface {
	Caret(int) (float32, float32, float32)
}) {
	n := utf8.RuneCountInString(c.text)
	offs := make([]int, n+1)
	pref := make([]float32, n+1)
	pos := 0
	for i := range n {
		offs[i] = pos
		x, _, _ := l.Caret(i)
		if i > 0 && x < pref[i-1] {
			x = pref[i-1]
		}
		pref[i] = x
		_, sz := utf8.DecodeRuneInString(c.text[pos:])
		pos += sz
	}
	offs[n] = len(c.text)
	pref[n] = c.size.w
	if n > 0 && pref[n] < pref[n-1] {
		pref[n] = pref[n-1]
	}
	c.offsets, c.prefix = offs, pref
}

// pillLine is the line under the pill's row: the live text, else (hint)
// what the user must do for the recording to start: answer macOS's
// microphone prompt; "" for none. A microphone or a speech model that is
// still starting shows only the starting icon (the user, 10-21 and
// 11-14: no text while it prepares; the recording works meanwhile).
func pillLine(s session.Snapshot) (text string, hint bool) {
	if text := liveLineText(s); text != "" {
		return text, false
	}
	if s.Waiting == session.WaitPermission {
		if w := uitext.WaitText(s); w != "" {
			return w, true
		}
	}
	return "", false
}

// liveLineText is the live text as its line shows it: its spaces and
// line breaks one space each.
func liveLineText(s session.Snapshot) string {
	return strings.Join(strings.Fields(liveText(s)), " ")
}

func (c *liveCaption) line(s session.Snapshot) (string, bool) {
	raw, src := liveTextWithSource(s)
	if raw != "" && c.id == s.ID && c.source == src && c.raw == raw {
		return c.text, false
	}
	text, hint := pillLine(s)
	if hint {
		src = liveHint
	} else if text == "" {
		src = liveNone
	}
	if c.id != s.ID || c.source != src || c.text != text {
		keepScroll := c.id == s.ID && c.source == src && src != liveNone && src != liveHint && c.hasPos
		scroll, prevBoxW := c.scroll, c.boxW
		*c = liveCaption{id: s.ID, source: src, text: text}
		if keepScroll {
			c.scroll, c.hasPos, c.boxW = scroll, true, prevBoxW
		}
	}
	c.raw = raw
	return text, hint
}

func (c *liveCaption) syncScroll(width float32, now time.Time, move bool) {
	c.measure()
	target := float64(width - c.size.w)
	if target >= 0 {
		target /= 2
	}
	prevTarget := c.scroll.Target()
	if c.hasPos && c.boxW > 0 && c.boxW != width {
		c.scroll.Shift(float64(width-c.boxW) / 2)
		prevTarget = c.scroll.Target()
	}
	snap := !move || !c.hasPos || (prevTarget < 0 && target >= 0) || (prevTarget >= 0 && target > prevTarget+4)
	if snap {
		c.scroll.Snap(target)
	} else {
		c.scroll.Set(target, now)
	}
	c.hasPos = true
	c.renderAt(width, float32(c.scroll.Now()))
}

func (c *liveCaption) stepScroll(now time.Time) bool {
	if !c.scroll.Moving() || c.text == "" || c.source == liveHint {
		return false
	}
	prev := c.scroll.Now()
	cur := c.scroll.Step(now)
	if cur == prev && c.hasSpan {
		return false
	}
	c.renderAt(c.boxW, float32(cur))
	return true
}

func (c *liveCaption) renderAt(width, curX float32) {
	if c.hasSpan && c.boxW == width && math.Abs(float64(c.renderX-curX)) < 1e-4 {
		return
	}
	c.boxW, c.renderX, c.hasSpan = width, curX, true
	if curX >= 0 {
		c.shown, c.at = c.text, curX
		c.spans = []ui.Span{liveSpan(c.text, ovLiveColor)}
		return
	}
	off := -curX
	if len(c.prefix) == len(c.offsets) && len(c.prefix) > 1 {
		c.shown, c.at, c.spans = c.fadeAt(off)
		c.at += curX
		return
	}
	sp := liveTextKey(c.text).span()
	c.shown, c.at, c.spans = fadeSpans(c.text, off, func(t string) float32 {
		if t == c.text {
			return c.size.w
		}
		sp.Text = t
		return ui.ShapeRichText([]ui.Span{sp}, sp.Style, 0).Width
	})
	c.at += curX
}

func (c *liveCaption) fadeAt(off float32) (string, float32, []ui.Span) {
	n := len(c.prefix) - 1
	lo := sort.Search(n, func(i int) bool { return c.prefix[i+1] > off })
	from := c.prefix[lo]
	var spans []ui.Span
	i := lo
	for ; i < n && c.prefix[i]-off < layout.FadeW; i++ {
		start := c.prefix[i] - off
		end := c.prefix[i+1] - off
		a := min(max(0, (start+end)/2)/layout.FadeW, 1)
		color := style.RGBA(255, 255, 255, ovLiveAlpha*(0.1+0.9*a))
		spans = append(spans, liveSpan(c.text[c.offsets[i]:c.offsets[i+1]], color))
	}
	if i < n {
		spans = append(spans, liveSpan(c.text[c.offsets[i]:], ovLiveColor))
	}
	return c.text[c.offsets[lo]:], from, spans
}

func (c *liveCaption) fit(width float32) {
	if c.hasSpan && c.boxW == width {
		return
	}
	c.measure() // Settings preview has no syncOverlayCaption
	target := width - c.size.w
	if target >= 0 {
		target /= 2
	}
	c.renderAt(width, target)
}

// liveLine renders the caption for the static Settings preview.
func (c *liveCaption) liveLine(width float32) {
	c.fit(width)
	box := ui.Row().Style(style.Width(width), style.Height(layout.LineH), style.NoShrink(true), style.Align(style.Center), style.Overflow(style.Clip)).Label(c.text)
	box.Children(func() {
		ui.Spans(c.spans).Style(style.NoWrap(true), style.NoShrink(true), style.FixedLineHeight(layout.LineH), style.X(c.at)).Label(c.shown)
	})
}

func liveSpan(text string, color style.Color) ui.Span {
	return ui.Span{Text: text, Style: style.Of(style.FontSize(layout.LiveSize), style.FontWeight(style.Weight(layout.LiveWeight)), style.TextColor(color))}
}

// fadeSpans returns the visible suffix, its origin and the spans fading
// in over layout.FadeW. Shape whole prefixes for kerning, but slice them
// directly. Bisect by rune as before, keeping the widths on both sides
// of the edge. Finding successive midpoints takes linear time overall.
func fadeSpans(text string, off float32, measure func(string) float32) (string, float32, []ui.Span) {
	if !utf8.ValidString(text) {
		text = string([]rune(text))
	}
	lo := 0
	var from, end float32
	for n := utf8.RuneCountInString(text); n > 0; {
		mid := lo
		for range n/2 + 1 {
			_, size := utf8.DecodeRuneInString(text[mid:])
			mid += size
		}
		if w := measure(text[:mid]); w <= off {
			lo, from = mid, w
			n -= n/2 + 1
		} else {
			end = w
			n /= 2
		}
	}
	var spans []ui.Span
	i, start := lo, from-off
	for i < len(text) && start < layout.FadeW {
		_, size := utf8.DecodeRuneInString(text[i:])
		if i != lo {
			end = measure(text[:i+size])
		}
		end -= off
		a := min(max(0, (start+end)/2)/layout.FadeW, 1)
		color := style.RGBA(255, 255, 255, ovLiveAlpha*(0.1+0.9*a))
		spans = append(spans, liveSpan(text[i:i+size], color))
		i, start = i+size, end
	}
	if i < len(text) {
		spans = append(spans, liveSpan(text[i:], ovLiveColor))
	}
	return text[lo:], from, spans
}

func liveTextWithSource(s session.Snapshot) (string, liveSource) {
	working := s.State == session.Composing || s.State == session.Delivering
	if d := strings.TrimSpace(s.Draft); d != "" && working {
		return d, liveDraft
	}
	if p := strings.TrimSpace(s.Partial); p != "" || !working {
		if p != "" {
			return p, livePartial
		}
		return "", liveNone
	}
	if sel := strings.TrimSpace(s.Selection); sel != "" {
		return sel, liveSelection
	}
	return "", liveNone
}

// liveText is the text the pill shows under it, the same in every flow
// (10-15, third round): the answer as the model writes it; until then
// what it works on: what the speech model heard so far (a file
// service's whole text, while it is cleaned up), else the selection it
// translates.
func liveText(s session.Snapshot) string {
	text, _ := liveTextWithSource(s)
	return text
}
