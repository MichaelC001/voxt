package main

// The overlay's size changes move (overlay.go): the live text that comes
// and grows, the pill that turns into the answer card, the time, a
// notice, a card's line. The face springs to its new size
// (layout.Motion, Voxt's spring) about its anchor edge, as the window did
// at once before.
//
// The window does not resize every frame: when a change starts, it takes
// the room the move needs (the larger of the face and its target, the
// face staying where it is in it), and the face's shape moves inside, the
// window's material (SetVibrancyStyle) inset to it frame by frame from the
// overlay's view, which draws that frame; once the face rests, the window
// shrinks to it again. The content keeps its new size from the start,
// centred and from the face's top, the face clipping it: text does not
// reflow on the way; a new face (the pill, a notice, the card) fades in.
// Frames come only while the face moves.
//
// Nothing moves with reduced motion (the app's setting, or macOS's), when
// the window shows again (it shows the new face at once, overlay.go's
// reveal), nor in tests without moveHook.

import (
	"time"

	"github.com/egoist/mygo"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// ovTime is the overlay's time: the clock's in tests.
func (a *app) ovTime() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	return time.Now()
}

// overlayCanMove says whether a size or live-scroll change animates.
func (a *app) overlayCanMove(move bool) bool {
	return move && (a.ov.opaque || !a.overlayNative()) && (a.overlayNative() || a.moveHook) && !a.prefs.Appearance.ReduceMotion
}

// overlayFit gives the face its new size w × h in mode: it moves there
// when it shows and may move (move), else it is there at once. It says
// the window's frame: the face's room while it moves.
func (a *app) overlayFit(mode overlayMode, w, h int, move bool) mygo.Rectangle {
	to := layout.Shape{W: float64(w), H: float64(h), R: float64(faceRadius(a.prefs.Overlay, mode, h))}
	if a.overlayCanMove(move) {
		now := a.ovTime()
		if faceKind(mode) != faceKind(a.ov.mode) {
			a.ov.modeAt = now
		}
		a.ov.motion.Set(to, now)
	} else {
		a.ov.motion.Snap(to)
		a.ov.modeAt = time.Time{}
	}
	rw, rh := w, h
	if a.ov.motion.Moving() {
		mw, mh := layout.Room(&a.ov.motion)
		rw, rh = max(mw, a.ov.roomW), max(mh, a.ov.roomH)
	}
	if a.ov.win != nil {
		switch mode {
		case ovRecording, ovWorking:
			// Click-through pill window: reserve its live room up front so
			// growing text springs inside a steady window without resizing.
			rw = max(rw, layout.LiveMaxW)
			rh = max(rh, layout.LiveH)
		case ovAnswer:
			// While a follow-up answer streams in, keep room up to CardMaxH so
			// new lines spring smoothly and the window settles once at the end.
			if v := a.cardNow(); v.conversation && v.busy {
				rh = max(rh, layout.CardMaxH)
			}
		}
	}
	a.ov.roomW, a.ov.roomH = rw, rh
	return layout.Frame(a.ov.area, a.prefs.Overlay, rw, rh)
}

// overlayFrameActive reports whether the overlay needs display-rate frames.
func (a *app) overlayFrameActive() bool {
	return a.ov.reveal || a.ov.motion.Moving() || a.contentAlpha() < 1 || a.ov.caption.scroll.Moving()
}

func (a *app) startOverlayFrameLoop() {
	if a.ov.frameLoop != nil && a.overlayFrameActive() {
		a.ov.frameLoop.Start()
	}
}

func (a *app) overlayTargetRoom() (int, int, bool) {
	wantW, wantH := a.ov.w, a.ov.h
	if a.ov.win != nil {
		switch a.ov.mode {
		case ovRecording, ovWorking:
			wantW = max(wantW, layout.LiveMaxW)
			wantH = max(wantH, layout.LiveH)
		case ovAnswer:
			if v := a.cardNow(); v.conversation && v.busy {
				return a.ov.roomW, a.ov.roomH, false
			}
		}
	}
	return wantW, wantH, a.ov.roomW != wantW || a.ov.roomH != wantH
}

// stepOverlayFrame advances face shape, fade-in opacity and live caption
// scroll for the current display frame without rebuilding the overlay tree.
func (a *app) stepOverlayFrame() bool {
	if a.ov.reveal {
		// This frame draws the new face: turn opaque on the next turn.
		a.ov.reveal = false
		a.dispatch(a.revealOverlay)
	}
	reduce := a.prefs.Appearance.ReduceMotion
	if !reduce && a.ovCtx != nil {
		reduce = a.ovCtx.Preferences().ReduceMotion
	}
	m := &a.ov.motion
	if reduce {
		if m.Moving() {
			m.Snap(m.Target())
		}
		a.ov.modeAt = time.Time{}
		if a.ov.caption.scroll.Moving() {
			a.ov.caption.scroll.Snap(a.ov.caption.scroll.Target())
		}
	}
	now := a.ovTime()
	prevShape := m.Now()
	wasMoving := m.Moving()
	wasFading := !a.ov.modeAt.IsZero()
	curShape := m.Step(now)
	alpha := a.contentAlpha()
	if curShape != prevShape || wasMoving || wasFading {
		a.syncOverlayMaterial()
		bumpOvSig(a.ov.frameRev)
	} else {
		a.syncOverlayMaterial()
	}
	if (a.ov.mode == ovRecording || a.ov.mode == ovWorking) && a.ov.caption.stepScroll(now) {
		bumpOvSig(a.ov.liveRev)
	}
	if !m.Moving() {
		if _, _, need := a.overlayTargetRoom(); need {
			a.dispatch(a.overlaySettle)
		}
	}
	return m.Moving() || alpha < 1 || a.ov.caption.scroll.Moving()
}

// overlaySettle shrinks the window to the face once it rests.
func (a *app) overlaySettle() {
	if !a.ov.shown || a.ov.motion.Moving() {
		return
	}
	wantW, wantH, need := a.overlayTargetRoom()
	if !need {
		return
	}
	a.ov.roomW, a.ov.roomH = wantW, wantH
	frame := layout.Frame(a.ov.area, a.prefs.Overlay, wantW, wantH)
	moved := frame != a.ov.frame
	a.ov.frame = frame
	if a.ov.win == nil {
		bumpOvSig(a.ov.frameRev)
		a.bumpOverlay()
		return
	}
	if moved {
		a.ov.win.SetContentBounds(frame)
	}
	a.syncOverlayMaterial()
	bumpOvSig(a.ov.frameRev)
}

// contentAlpha is how opaque the face's content is: a new face's fades in.
func (a *app) contentAlpha() float64 {
	if a.ov.modeAt.IsZero() {
		return 1
	}
	v := layout.ContentAlpha(a.ovTime().Sub(a.ov.modeAt))
	if v >= 1 {
		a.ov.modeAt = time.Time{}
	}
	return v
}

func overlayVibrancyStyle(o settings.Overlay, roomW, roomH int, s layout.Shape) mygo.VibrancyStyle {
	top, right, bottom, left := layout.Inset(o, roomW, roomH, s)
	return mygo.VibrancyStyle{
		Frame:  mygo.Rectangle{Width: roomW + 2*layout.Pad, Height: roomH + 2*layout.Pad},
		Top:    top,
		Right:  right,
		Bottom: bottom,
		Left:   left,
		Radius: s.R,
		Dark:   true,
	}
}

// syncOverlayMaterial shapes the window's material to the face where it
// is: inside the shadow's margin and its room's free part, with the
// face's corners, dark. Giving Frame has MyGo present Metal frames in the
// same Core Animation transaction as the material, preventing edge flash.
func (a *app) syncOverlayMaterial() {
	if a.ov.win == nil || a.ov.roomW <= 0 || a.ov.roomH <= 0 {
		return
	}
	style := overlayVibrancyStyle(a.prefs.Overlay, a.ov.roomW, a.ov.roomH, a.ovShapeNow())
	if style != a.ov.style {
		a.ov.style = style
		a.ov.win.SetVibrancyStyle(style)
	}
}

func (a *app) ovShapeNow() layout.Shape {
	s := a.ov.motion.Now()
	if s.W == 0 && a.ov.w > 0 {
		return layout.Shape{W: float64(a.ov.w), H: float64(a.ov.h), R: float64(faceRadius(a.prefs.Overlay, a.ov.mode, a.ov.h))}
	}
	return s
}

func (a *app) ovFaceOverflow() mygostyle.OverflowMode {
	s := a.ovShapeNow()
	if s.W < float64(a.ov.w) || s.H < float64(a.ov.h) {
		return mygostyle.Clip
	}
	return mygostyle.Visible
}

// faceFit sizes the face as it moves: s is its shape now, w × h its
// target, at which its content lays out (centred, from the face's top,
// clipped by it), alpha the content's opacity. The zero value leaves the
// face filling its parent (the settings' preview).
type faceFit struct {
	s     layout.Shape
	w, h  int
	alpha float32
}

// face sizes e, the face.
func (f faceFit) face(e ui.Element) ui.Element {
	if f.w == 0 {
		return e
	}
	e = e.Style(
		mygostyle.Width(float32(f.s.W)),
		mygostyle.Height(float32(f.s.H)),
		mygostyle.NoShrink(true),
		mygostyle.Radius(float32(f.s.R)),
		mygostyle.Align(mygostyle.Center),
		mygostyle.Justify(mygostyle.Start),
	)
	if f.s.W < float64(f.w) || f.s.H < float64(f.h) {
		e = e.Style(mygostyle.Overflow(mygostyle.Clip)) // only while smaller than its content: a clip shades the edge's pixels a little
	}
	return e
}

// content lays out fn, the face's content, at the target size.
func (f faceFit) content(fn func()) {
	if f.w == 0 {
		fn()
		return
	}
	e := ui.Column().Style(mygostyle.Width(float32(f.w-2*layout.Border)), mygostyle.Height(float32(f.h-2*layout.Border)), mygostyle.NoShrink(true))
	if f.alpha < 1 {
		e.Style(ui.LiveOpacity(f.alpha))
	}
	e.Children(fn)
}

// faceKind tells the faces apart whose content differs: the pill (the
// recording's and the work's), a notice, the card.
func faceKind(m overlayMode) overlayMode {
	if m == ovWorking {
		return ovRecording
	}
	return m
}

// overlayJustify places the face in its room: on the anchor edge.
func (a *app) overlayJustify() mygostyle.Alignment {
	if a.prefs.Overlay.Position == "top" {
		return mygostyle.Start
	}
	return mygostyle.End
}
