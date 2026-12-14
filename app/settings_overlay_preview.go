package main

// Settings → Overlay style's preview (settings_overlay.go), after
// Inboxly's notch preview: at the top of the section, a switch of the
// overlay's states over a strip of desktop, and the overlay in the state
// chosen, drawn by the overlay's own code (overlayPill, cardFace,
// noticeFace) with the section's settings as they move: at the bottom or
// the top of the strip, its distance from that edge across the strip's
// room, as opaque, as round, with the time and the live text when they
// show. The strip is a desktop scaled down: the overlay keeps its size
// against it, so a narrow dialog shows both smaller. It is a picture: a
// cover over it takes the clicks, nothing in it runs.

import (
	_ "embed"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// The preview's states, in the order of its switch.
const (
	ovPreviewRecording = iota // the pill and its waveform; the live text under it
	ovPreviewWorking          // the loader; the answer being written under it
	ovPreviewAnswer           // a Rewrite answer's card
	ovPreviewNotice           // an error's notice
	ovPreviewStates
)

// ovPreviewNames name the states in tests and snapshots.
var ovPreviewNames = [ovPreviewStates]string{"recording", "working", "answer", "notice"}

// ovPreviewLabels are the switch's labels.
func ovPreviewLabels() []string {
	return []string{i18n.T("Recording"), i18n.X("overlay preview", "Processing"), i18n.X("overlay preview", "Answer"), i18n.X("overlay preview", "Error")}
}

// The stage: a piece of desktop ovStageW × ovStageH overlay DIPs, scaled
// down to the section's width (ovStageMinScale at the least), its corners
// radiusCard; the face at least ovPreviewInset from its edge, the
// distance from the edge, from none to ovMaxMargin, across the room the
// face leaves.
const (
	ovStageW        = 560
	ovStageH        = 156
	ovStageMinScale = 0.6
	ovPreviewInset  = 12
)

// previewSession is the recording the preview shows: Transcribe, seven
// seconds in, a few words on the waveform (bars 4 to 20 high, as speech
// moves them). The overlay check (overlay_check.go) takes its levels.
func previewSession() session.Snapshot {
	t0 := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	levels := []float64{0.22, 0.38, 0.52, 0.66, 0.3, 0.2, 0.36, 0.6, 0.76, 0.42, 0.22, 0.4, 0.58, 0.32, 0.24, 0.48}
	return session.Snapshot{Kind: store.KindTranscribe, State: session.Recording, StartedAt: t0, HeardAt: t0, StoppedAt: t0.Add(7 * time.Second), Levels: levels}
}

// ovPreviewTexts are the preview's sample texts in the UI's language:
// what is said, as it is recognised; the cleaned-up text being written;
// a Rewrite answer.
func ovPreviewTexts() (said, draft, answer string) {
	switch i18n.Locale() {
	case "zh-Hans":
		return "明天下午三点开会，讨论一下发布计划", "明天下午 3 点开会，讨论发布计划。",
			"大家好，发布改到周四，引导页和历史页先完成。谢谢大家！"
	case "es":
		return "Nos vemos mañana a las tres", "Nos vemos mañana a las 15:00.",
			"Hola equipo, el lanzamiento pasa al jueves: primero terminamos la guía y el historial. ¡Gracias!"
	}
	return "Let's meet at three tomorrow", "Let's meet at 3 pm tomorrow.",
		"Hi team, the release moves to Thursday: the onboarding and the history page come first. Thanks!"
}

// previewPillSession is the session the pill shows in state, its live
// text the overlay's (pillSession): none when it is hidden.
func previewPillSession(state int, o settings.Overlay) session.Snapshot {
	s := previewSession()
	said, draft, _ := ovPreviewTexts()
	s.Partial = said
	if state == ovPreviewWorking {
		s.State, s.Draft = session.Composing, draft
	}
	if o.HideLiveText {
		s.Partial, s.Draft = "", ""
	}
	return s
}

// previewCard is the Rewrite answer the card shows: its actions as after
// a session whose answer could not be inserted.
func previewCard() cardView {
	_, _, answer := ovPreviewTexts()
	return cardView{kind: store.KindRewrite, title: uitext.CardTitle(store.KindRewrite, ""), text: answer,
		canInsert: true, canCopy: true, canFollowUp: true}
}

// previewNotice is the notice the preview shows: an error with an action.
func previewNotice() *sessionNotice {
	text, more, action := sessionProblemText(&session.Problem{Code: session.ProblemMicrophone})
	return &sessionNotice{text: text, more: more, action: action}
}

// The preview's background: a desktop picture (Voxt's, Apache-2.0: see
// NOTICE), decoded once.
//
//go:embed assets/overlay-preview-background.png
var ovPreviewPNG []byte

var ovPreviewBackground = sync.OnceValue(func() *ui.Bitmap {
	b, _ := ui.DecodeBitmap(ovPreviewPNG)
	return b
})

// overlayPreview is the preview: its switch, then the stage.
func (a *app) overlayPreview() {
	c := ui.Current()
	t := curTheme(c)
	f := &a.settingsForm.ovStyle
	f.preview = min(max(f.preview, 0), ovPreviewStates-1)
	ui.Column().Key("ov-preview-group").Style(style.Gap(px(t, sp2)), style.NoShrink(true)).Children(func() {
		segmentedFit(bindSig(a, &f.preview), ovPreviewLabels()...).Key("ov-preview-seg").Label(i18n.T("Preview state")).OnChange(func() {
			f.preview = bindSig(a, &f.preview).Get()
			a.bump()
		})
		a.overlayStage()
	})
}

// overlayStage is the strip of desktop and the overlay on it, in the
// state chosen, scaled to the section's width (as last laid out).
func (a *app) overlayStage() {
	f := &a.settingsForm.ovStyle
	o := a.prefs.Overlay
	box := ui.Box().Key("ov-preview").Style(style.Width(style.Fill), style.MinWidth(0), style.NoShrink(true), style.Radius(radiusCard), style.Overflow(style.Clip), style.Background(style.RGB(40, 90, 170))).Role(ui.RoleGroup).Label(i18n.T("Preview of the overlay"))
	// The scale follows the box's width as laid out (MyGo 1.0: Bounds in
	// the view's body is the new element's, 0); previewW keeps the last
	// width for a box made anew, until it is laid out.
	size := box.Size()
	width := func() float32 {
		if w := size.Get().Width; w > 0 {
			f.previewW = w
		}
		return f.previewW
	}
	scale := func() float32 {
		if w := width(); w > 0 {
			return min(max(w/ovStageW, ovStageMinScale), 1)
		}
		return 0.8
	}
	box.Style(style.Height(func() float32 { return float32(math.Round(float64(ovStageH * scale()))) }))
	box.Children(func() {
		if bg := ovPreviewBackground(); bg != nil {
			ui.Image(bg).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
		}
		stageW := func() float32 { return max(width()/scale(), ovStageW) }
		stage := ui.Box().Key("ov-preview-stage").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(stageW), style.Height(ovStageH), style.Origin(0, 0), style.Scale(scale))
		stage.Style(a.fades.settingsTab.show(itoa(f.preview))).Children(func() {
			// The overlay's theme without its Background: Themed paints
			// it (the dark theme's) over the desktop picture.
			ui.Themed(overlayTheme()).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent)).Children(func() {
				a.previewFace(o, f.preview)
			})
		})
		// Over it all, it takes the clicks: nothing in the preview runs.
		ui.Box().Key("ov-preview-cover").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	})
}

// previewFace places the overlay's face in state on the stage, where o
// puts it, and draws it with the overlay's code.
func (a *app) previewFace(o settings.Overlay, state int) {
	measure := func(k ovSized) (float32, float32) {
		l := ui.ShapeRichText([]ui.Span{k.span()}, style.Of(style.FontSize(k.size), style.FontWeight(style.Weight(k.weight))), k.wrap)
		return l.Width, l.Height
	}
	var w, h int
	var draw func()
	switch state {
	case ovPreviewAnswer:
		v := previewCard()
		body := float32(0)
		for _, b := range cardBlocks(v) {
			_, bh := measure(b.text)
			body += b.gap + bh
		}
		w, h = layout.AnswerW, layout.CardChrome+min(int(math.Ceil(float64(body))), layout.CardBodyMax)
		draw = func() {
			faceStyle(ui.Column().Key("ov-preview-face"), o, ovAnswer, h).Children(func() {
				cardFace{v: v, h: h, top: o.Position == "top"}.view()
			})
		}
	case ovPreviewNotice:
		n := previewNotice()
		tw, _ := measure(noticeText(n.text))
		w, h = layout.NoticeWidth(tw, noticeActionLabel(n.action) != ""), layout.PillH
		draw = func() { noticeFace(n, o, h, faceFit{}, nil) }
	default:
		mode := ovRecording
		if state == ovPreviewWorking {
			mode = ovWorking
		}
		s := previewPillSession(state, o)
		row := layout.RowWidth(mode == ovRecording && o.ShowTime, 0)
		w, h = row+2*layout.PillPadX, layout.PillH
		if text, _ := pillLine(s); text != "" {
			tw, _ := measure(liveTextKey(text))
			w, h = layout.LiveWidth(row, tw), layout.LiveH
		}
		draw = func() {
			faceStyle(ui.Column().Key("ov-preview-face"), o, mode, h).Children(func() {
				overlayPill(s, mode, pillLook{time: o.ShowTime, w: w})
			})
		}
	}
	room := max(ovStageH-h-2*ovPreviewInset, 0)
	off := float32(ovPreviewInset) + float32(room)*float32(min(max(o.Margin, 0), ovMaxMargin)/ovMaxMargin)
	place := ui.Row().Key("ov-preview-place").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Height(float32(h)), style.Justify(style.Center))
	if o.Position == "top" {
		place.Style(style.Top(off))
	} else {
		place.Style(style.Bottom(off))
	}
	place.Children(func() {
		ui.Box().Key("ov-preview-pill").Style(style.Width(float32(w)), style.Height(float32(h)), style.NoShrink(true)).Children(func() {
			// The blur of what is under it (the window's material, on the
			// Mac), then the face, positioned too to paint over the blur.
			ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(faceRadius(o, ovModeOf(state), h))).Material(glass.Blur{Radius: 8})
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0)).Children(draw)
		})
	})
}

// ovModeOf is the overlay's mode for a preview state.
func ovModeOf(state int) overlayMode {
	return [ovPreviewStates]overlayMode{ovRecording, ovWorking, ovAnswer, ovNotice}[state]
}
