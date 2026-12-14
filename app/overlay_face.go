package main

// The overlay's face (overlay.go): its view, the pill's material and row,
// the live line, the group's name, the working and notice texts and the
// features' icons.

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// overlayView is the overlay window's content.
func (a *app) overlayView() {
	c := ui.Current()
	a.ovCtx = c
	// The root draws the theme's background unless told not to: in this
	// transparent window only the face may show.
	c.Root().Style(style.Background(style.Transparent))
	a.ov.frameLoop = ui.OnFrame(func(ui.Frame) bool {
		a.bumpOverlay()
		return a.ov.motion.Moving() || a.contentAlpha() < 1
	})
	ui.Themed(overlayTheme()).Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent),
		style.Padding(layout.Pad), style.Align(style.Center),
		style.Justify(func() style.Alignment { a.ovRev.Get(); return a.overlayJustify() }),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.ovRev.Get()
			a.overlayMeasure()
			if a.ov.reveal {
				// This frame draws the new face: opaque from the next one.
				a.ov.reveal = false
				a.dispatch(a.revealOverlay)
			}
			motion := a.overlayMotion()
			if !motion {
				c.DisableAnimations()
			}
			a.overlayTick(motion)
			a.drawOverlayFace(a.overlayFaceFit(), motion)
		})
	})
}

// Keep just the next tick for the waveform, spinner or clock.
func (a *app) overlayTick(motion bool) {
	c := ui.Current()
	if a.ov.tickCancel != nil {
		a.ov.tickCancel()
		a.ov.tickCancel = nil
	}
	switch {
	case motion && (a.ov.mode == ovRecording || a.ov.mode == ovWorking || a.ov.mode == ovAnswer && (a.cardRecording() || a.cardNow().spinning())):
		a.ov.tickCancel = c.After(layout.Tick, a.bumpOverlay)
	case a.ov.mode == ovRecording && a.prefs.Overlay.ShowTime:
		a.ov.tickCancel = c.After(250*time.Millisecond, a.bumpOverlay) // the time
	}
}

// The face and its contents move together inside the window's fixed padding.
func (a *app) drawOverlayFace(fit faceFit, motion bool) {
	o := a.prefs.Overlay
	switch a.ov.mode {
	case ovAnswer:
		// Voxt's card does not move (isMovableByWindowBackground off):
		// its text is selectable.
		fit.face(faceStyle(ui.Column().Key("ov-face"), o, ovAnswer, a.ov.h)).Children(func() {
			fit.content(a.overlayCard)
		})
	case ovNotice:
		a.overlayNotice(fit)
	default:
		look := pillLook{time: a.prefs.Overlay.ShowTime, motion: motion, phase: a.overlayPhase(), w: a.ov.w}
		if a.ov.mode == ovRecording || a.ov.mode == ovWorking {
			look.caption = &a.ov.caption
		}
		// The pointer goes through it (passThrough): nothing to drag.
		fit.face(faceStyle(ui.Column().Key("ov-face"), o, a.ov.mode, a.ov.h)).Children(func() {
			fit.content(func() {
				overlayPill(a.pillSession(), a.ov.mode, look) // mute_link.go: the output's note
			})
		})
	}
}

// Colours of the face; the live text's is Voxt's: white, 85 %.
var (
	ovText      = style.RGB(245, 245, 247)
	ovText2     = style.RGBA(235, 235, 245, 0.62)
	ovIcon      = style.RGBA(255, 255, 255, 0.92)
	ovLiveColor = style.RGBA(255, 255, 255, ovLiveAlpha)
)

const ovLiveAlpha = 0.85

// faceRadius is the face's corner radius in mode, h DIPs high: the
// setting's, at most a capsule for the pill.
func faceRadius(o settings.Overlay, mode overlayMode, h int) float32 {
	radius := float32(o.Radius)
	if mode != ovAnswer {
		radius = min(radius, float32(h)/2)
	}
	return radius
}

// faceStyle gives e, the face, its look in mode, h DIPs high: the radius,
// the translucent fill, the hairline and the shadow. Give it children.
func faceStyle(e ui.Element, o settings.Overlay, mode overlayMode, h int) ui.Element {
	return e.Style(
		style.Width(style.Fill), style.Height(style.Fill),
		style.Radius(faceRadius(o, mode, h)),
		style.Background(style.RGBA(22, 22, 26, layout.FaceAlpha(o))),
		style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.12)),
		style.Shadow(style.BoxShadow{X: 0, Y: layout.ShadowY, Blur: layout.ShadowBlur, Color: style.RGBA(0, 0, 0, layout.ShadowA)}),
	)
}

// pillLook is how the pill draws: with the time, moving, at phase
// seconds, w DIPs wide.
type pillLook struct {
	caption *liveCaption
	time    bool
	motion  bool
	phase   float64
	w       int
}

// overlayPill is the recording and working pill of s in mode, look.w
// wide: the feature's icon, the waveform or the loader, the time and the
// matched group when they show, in a row centred in the pill (Voxt's
// compact card); with live text the row and the text's line under it,
// both centred, in the wider padding of Voxt's card with text.
func overlayPill(s session.Snapshot, mode overlayMode, look pillLook) {
	if look.caption == nil { // Settings preview
		look.caption = &liveCaption{}
	}
	text, hint := look.caption.line(s)
	// The face's border takes layout.Border of its padding (MyGo's border box).
	col := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(layout.PillPadY-layout.Border, layout.PillPadX-layout.Border))
	if text != "" {
		col.Style(style.Padding(layout.LivePadY-layout.Border, layout.LivePadX-layout.Border), style.Gap(layout.LiveGap))
	}
	col.Children(func() {
		ui.Row().Style(style.Height(layout.RowH), style.NoShrink(true), style.Gap(layout.Gap), style.Align(style.Center)).Children(func() {
			if mode == ovRecording && s.Waiting != session.WaitNone {
				startingIcon(s, look)
			} else {
				ui.Box().Style(style.Width(layout.IconSlot), style.Height(layout.RowH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(overlayKindIcon(s.Kind).Bold).Style(style.Width(layout.IconSize), style.Height(layout.IconSize), style.TextColor(ovIcon), style.NoShrink(true)).Label(uitext.KindTitle(s.Kind))
				})
			}
			if mode == ovRecording {
				waveform(s.Levels, !s.HeardAt.IsZero(), look)
				if look.time {
					ui.Box().Style(style.Width(layout.TimeW), style.Height(layout.RowH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text(clock(s.Elapsed(time.Now()))).Style(style.FontSize(12), style.Font("monospace"), style.TextColor(ovText2), style.SingleLine(true), style.NoShrink(true))
					})
				}
			} else {
				overlayLoader(uitext.WorkingText(s), look)
			}
			if name := uitext.SceneShort(s); name != "" {
				ui.Text(name).Style(style.FontSize(layout.SceneSize), style.TextColor(ovText2), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(layout.SceneMaxW), style.MinWidth(0), style.Shrink(1)).
					Label(i18n.T("App enhancement: %s", uitext.SceneLabel(s)))
			}
		})
		switch {
		case hint:
			// What it waits for, centred and dim, until the live text comes.
			ui.Row().Key("ov-wait").Style(style.Width(float32(max(look.w, layout.PillW)-2*layout.LivePadX)), style.Height(layout.LineH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip)).Children(func() {
				ui.Text(text).Style(style.FontSize(layout.LiveSize), style.FontWeight(style.Weight(layout.LiveWeight)), style.TextColor(ovText2), style.SingleLine(true), style.NoShrink(true))
			})
		case text != "":
			look.caption.liveLine(float32(max(look.w, layout.PillW)-2*layout.LivePadX), look.motion)
		}
	})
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

// startingIcon is the pill's icon while the microphone or the speech
// model starts: Voxt's initializing hourglass (icons.VoxtStarting), which
// turns, swells and brightens (layout.Starting); still without motion.
func startingIcon(s session.Snapshot, look pillLook) {
	deg, scale, alpha := layout.Starting(look.phase, look.motion)
	ui.Box().Key("ov-starting").Style(style.Width(layout.IconSlot), style.Height(layout.RowH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Label(uitext.WaitText(s)).Children(func() {
		ui.Icon(icons.VoxtStarting.Bold).Style(
			style.Width(layout.IconSize), style.Height(layout.IconSize),
			style.TextColor(style.RGBA(255, 255, 255, float32(alpha))),
			style.NoShrink(true),
			style.Scale(float32(scale)),
			style.Rotate(float32(deg)),
		)
	})
}

// liveLineText is the live text as its line shows it: its spaces and
// line breaks one space each.
func liveLineText(s session.Snapshot) string {
	return strings.Join(strings.Fields(liveText(s)), " ")
}

func (c *liveCaption) line(s session.Snapshot) (string, bool) {
	raw := liveText(s)
	if raw != "" && c.id == s.ID && c.raw == raw {
		return c.text, false
	}
	text, hint := pillLine(s)
	if c.id != s.ID || c.text != text {
		*c = liveCaption{id: s.ID, text: text}
	}
	c.raw = raw
	return text, hint
}

func (c *liveCaption) fit(width float32) {
	if c.spans != nil && c.width == width {
		return
	}
	c.measure() // Settings preview has no overlayMeasure
	c.width = width
	x := width - c.size.w
	if x >= 0 {
		c.shown, c.at = c.text, x/2
		c.spans = []ui.Span{liveSpan(c.text, ovLiveColor)}
		return
	}
	sp := liveTextKey(c.text).span()
	c.shown, c.at, c.spans = fadeSpans(c.text, -x, func(t string) float32 {
		if t == c.text {
			return c.size.w
		}
		sp.Text = t
		return ui.ShapeRichText([]ui.Span{sp}, sp.Style, 0).Width
	})
	c.at += x
}

// liveLine is centred while it fits, else scrolled so that its newest
// words show at the right edge, sliding left as more come (180 ms,
// Voxt's 0.2 s ease-out).
func (c *liveCaption) liveLine(width float32, motion bool) {
	c.fit(width)
	box := ui.Row().Style(style.Width(width), style.Height(layout.LineH), style.NoShrink(true), style.Align(style.Center), style.Overflow(style.Clip)).Label(c.text)
	box.Children(func() {
		attrs := []style.Attr{style.NoWrap(true), style.NoShrink(true), style.FixedLineHeight(layout.LineH), style.X(c.at)}
		if motion {
			attrs = append(attrs, ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}}))
		}
		ui.Spans(c.spans).Style(attrs...).Label(c.shown)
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

// liveText is the text the pill shows under it, the same in every flow
// (10-15, third round): the answer as the model writes it; until then
// what it works on: what the speech model heard so far (a file
// service's whole text, while it is cleaned up), else the selection it
// translates.
func liveText(s session.Snapshot) string {
	working := s.State == session.Composing || s.State == session.Delivering
	if d := strings.TrimSpace(s.Draft); d != "" && working {
		return d
	}
	if p := strings.TrimSpace(s.Partial); p != "" || !working {
		return p
	}
	return strings.TrimSpace(s.Selection)
}

// overlayKindIcon is a feature's icon in the overlay: Voxt's mode icons
// (10-15: the overlay's icons are Voxt's, the app's pages keep Solar's).
func overlayKindIcon(k store.Kind) icons.Icon {
	switch k {
	case store.KindTranslate:
		return icons.VoxtTranslate
	case store.KindRewrite:
		return icons.VoxtRewrite
	}
	return icons.VoxtTranscribe
}

// kindIcon is a feature's icon; uitext.KindTitle its name.
func kindIcon(k store.Kind) icons.Icon {
	switch k {
	case store.KindTranslate:
		return translateIcon
	case store.KindRewrite:
		return rewriteIcon
	}
	return transcribeIcon
}

// overlayNotice is a notice: the pill with an icon and one line in place
// of the waveform; with an action, a click on it runs the action.
func (a *app) overlayNotice(fit faceFit) {
	if a.notice != nil {
		noticeFace(a.notice, a.prefs.Overlay, a.ov.h, fit, a)
	}
}

// noticeFace draws the notice n with the look o, h DIPs high, fit as
// it moves; a click on its action runs it in the app live (nil: the
// settings' preview, where nothing runs).
func noticeFace(n *sessionNotice, o settings.Overlay, h int, fit faceFit, live *app) {
	c := ui.Current()
	t := c.Theme()
	label := noticeActionLabel(n.action)
	content := func() {
		// Centred, as the pill's row: a notice narrower than layout.NoticeW
		// keeps its sides even. The border takes layout.Border of the padding.
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, layout.PillPadX-layout.Border), style.Gap(layout.Gap), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ic, col := icons.DangerCircle, tok(t).Danger
			if n.warn {
				ic, col = icons.DangerTriangle, tok(t).Warning
			}
			ui.Box().Style(style.Width(layout.IconSlot), style.Height(layout.RowH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(ic.Bold).Style(style.Width(layout.IconSize), style.Height(layout.IconSize), style.TextColor(col), style.NoShrink(true))
			})
			ui.Text(n.text).Style(style.FontSize(layout.NoticeSize), style.TextColor(ovText), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
			if label != "" {
				ui.Icon(icons.AltArrowRight.Linear).Style(style.Width(14), style.Height(14), style.TextColor(ovText2), style.NoShrink(true), style.Margin(0, 0, 0, -2))
			}
		})
	}
	if label == "" {
		fit.face(faceStyle(ui.Column().Key("ov-face"), o, ovNotice, h)).DragWindow().Label(n.text).Children(func() { fit.content(content) })
		return
	}
	b := fit.face(faceStyle(ui.ButtonBase().Key("ov-notice"), o, ovNotice, h)).Style(
		style.Hover(style.Background(style.RGBA(34, 34, 40, min(layout.FaceAlpha(o)+0.06, 1)))),
	).Label(n.text + " · " + label)
	b.Children(func() { fit.content(content) }).OnClick(func() {
		if live != nil {
			live.noticeAction(n.action)
		}
	})
}
