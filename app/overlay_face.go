package main

// The overlay's face (overlay.go): its view, the pill's material and row,
// the live line, the group's name, the working and notice texts and the
// features' icons.

import (
	"time"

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

// overlayView is the overlay window's content. The face, live caption
// and answer card stay mounted across motion frames and animation ticks
// so spring/scroll updates never tear down the tree.
func (a *app) overlayView() {
	c := ui.Current()
	a.ovCtx = c
	a.ensureOvSignals()
	// The root draws the theme's background unless told not to: in this
	// transparent window only the face may show.
	c.Root().Style(style.Background(style.Transparent))
	ui.Effect(func() {
		_ = a.ovRev.Get()
		if !a.overlayMotion() {
			c.DisableAnimations()
		}
	})
	a.stepOverlayFrame()
	a.ov.frameLoop = ui.OnFrame(func(ui.Frame) bool {
		return a.stepOverlayFrame()
	})
	if !a.overlayFrameActive() {
		a.ov.frameLoop.Stop()
	}
	a.syncOverlayTick()
	ui.Themed(overlayTheme()).Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent),
		style.Padding(layout.Pad), style.Align(style.Center),
		style.Justify(func() style.Alignment { a.ovRev.Get(); return a.overlayJustify() }),
	).Children(func() {
		type faceKey struct {
			kind         overlayMode
			noticeAction bool
			noticeSeq    int
		}
		ui.DynamicOn(func() faceKey {
			_ = a.ovRev.Get()
			if a.ov.mode == ovNotice && a.notice != nil {
				return faceKey{kind: ovNotice, noticeAction: noticeActionLabel(a.notice.action) != "", noticeSeq: a.notice.seq}
			}
			return faceKey{kind: faceKind(a.ov.mode)}
		}, func(fk faceKey) {
			a.drawOverlayFace(fk.kind, fk.noticeAction)
		})
	})
}

// syncOverlayTick keeps just the next timer for the waveform, loader,
// spinner or recording clock. Ticks bump only tickRev, never rebuilding
// the face, live caption or answer card.
func (a *app) syncOverlayTick() {
	if a.ov.tickCancel != nil {
		a.ov.tickCancel()
		a.ov.tickCancel = nil
	}
	if a.ovCtx == nil || !a.ov.shown {
		return
	}
	motion := a.overlayMotion()
	var every time.Duration
	switch {
	case motion && (a.ov.mode == ovRecording || a.ov.mode == ovWorking || a.ov.mode == ovAnswer && (a.cardRecording() || a.cardNow().spinning())):
		every = layout.Tick
	case a.ov.mode == ovRecording && a.prefs.Overlay.ShowTime:
		every = 250 * time.Millisecond
	}
	if every > 0 {
		a.ov.tickCancel = a.ovCtx.After(every, a.tickOverlay)
	}
}

func (a *app) tickOverlay() {
	a.ov.tickCancel = nil
	if !a.ov.shown {
		return
	}
	bumpOvSig(a.ov.tickRev)
	a.syncOverlayTick()
}

// The face and its contents move together inside the window's fixed padding.
func (a *app) drawOverlayFace(kind overlayMode, noticeAction bool) {
	if kind == ovNotice {
		a.overlayNoticeLive(noticeAction)
		return
	}
	a.bindFaceBox(ui.Column().Key("ov-face")).Children(func() {
		a.bindFaceContent(func() {
			if kind == ovAnswer {
				ui.Dynamic(func() {
					_ = a.ov.cardRev.Get()
					a.overlayCard()
				})
				return
			}
			a.overlayPillLive()
		})
	})
}

func (a *app) bindFaceBox(e ui.Element) ui.Element {
	return e.Style(
		style.Width(func() float32 { _ = a.ov.frameRev.Get(); return float32(a.ovShapeNow().W) }),
		style.Height(func() float32 { _ = a.ov.frameRev.Get(); return float32(a.ovShapeNow().H) }),
		style.NoShrink(true),
		style.Radius(func() float32 { _ = a.ov.frameRev.Get(); return float32(a.ovShapeNow().R) }),
		style.Background(func() style.Color {
			_ = a.ovRev.Get()
			return style.RGBA(22, 22, 26, layout.FaceAlpha(a.prefs.Overlay))
		}),
		style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.12)),
		style.Shadow(style.BoxShadow{X: 0, Y: layout.ShadowY, Blur: layout.ShadowBlur, Color: style.RGBA(0, 0, 0, layout.ShadowA)}),
		style.Align(style.Center), style.Justify(style.Start),
		style.Overflow(func() style.OverflowMode { _ = a.ov.frameRev.Get(); return a.ovFaceOverflow() }),
	)
}

func (a *app) bindFaceContent(fn func()) {
	ui.Column().Style(
		style.Width(func() float32 { _ = a.ov.frameRev.Get(); return float32(max(a.ov.w-2*layout.Border, 0)) }),
		style.Height(func() float32 { _ = a.ov.frameRev.Get(); return float32(max(a.ov.h-2*layout.Border, 0)) }),
		style.NoShrink(true),
		ui.LiveOpacity(func() float32 { _ = a.ov.frameRev.Get(); return float32(a.contentAlpha()) }),
	).Children(fn)
}

func (a *app) overlayNoticeLive(hasAction bool) {
	n := a.notice
	if n == nil {
		return
	}
	c := ui.Current()
	t := curTheme(c)
	label := noticeActionLabel(n.action)
	content := func() {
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
	if !hasAction {
		a.bindFaceBox(ui.Column().Key("ov-face")).DragWindow().Label(n.text).Children(func() { a.bindFaceContent(content) })
		return
	}
	a.bindFaceBox(ui.ButtonBase().Key("ov-notice")).Style(
		style.Hover(style.Background(style.RGBA(34, 34, 40, min(layout.FaceAlpha(a.prefs.Overlay)+0.06, 1)))),
	).Label(n.text + " · " + label).Children(func() { a.bindFaceContent(content) }).OnClick(func() {
		a.noticeAction(n.action)
	})
}

func (a *app) ovLiveBoxWidth() float32 {
	return float32(max(a.ov.w, layout.PillW) - 2*layout.LivePadX)
}

func (a *app) syncOverlayCaption(move bool) {
	if a.ov.mode != ovRecording && a.ov.mode != ovWorking {
		return
	}
	text, hint := a.ov.caption.line(a.pillSession())
	if text == "" || hint {
		return
	}
	if a.measureHook != nil && a.ovCtx == nil {
		return
	}
	a.ov.caption.syncScroll(a.ovLiveBoxWidth(), a.ovTime(), a.overlayCanMove(move))
}

func (a *app) overlayPillLive() {
	hasLine := func() bool {
		_ = a.ov.liveRev.Get()
		return a.ov.caption.text != ""
	}
	ui.Column().Style(
		style.Width(style.Fill), style.Height(style.Fill),
		style.Align(style.Center), style.Justify(style.Center),
		style.Padding(func() style.Edges {
			if hasLine() {
				v, h := float32(layout.LivePadY-layout.Border), float32(layout.LivePadX-layout.Border)
				return style.Edges{Top: v, Right: h, Bottom: v, Left: h}
			}
			v, h := float32(layout.PillPadY-layout.Border), float32(layout.PillPadX-layout.Border)
			return style.Edges{Top: v, Right: h, Bottom: v, Left: h}
		}),
		style.Gap(func() float32 {
			if hasLine() {
				return layout.LiveGap
			}
			return 0
		}),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.ov.tickRev.Get()
			look := pillLook{time: a.prefs.Overlay.ShowTime, motion: a.overlayMotion(), phase: a.overlayPhase(), w: a.ov.w}
			overlayPillTopRow(a.pillSession(), a.ov.mode, look)
		})
		ui.DynamicOn(func() int {
			_ = a.ov.liveRev.Get()
			switch {
			case a.ov.caption.text == "":
				return 0
			case a.ov.caption.source == liveHint:
				return 1
			default:
				return 2
			}
		}, func(kind int) {
			switch kind {
			case 1:
				ui.Row().Key("ov-wait").Style(
					style.Width(func() float32 { _ = a.ov.liveRev.Get(); return a.ovLiveBoxWidth() }),
					style.Height(layout.LineH), style.NoShrink(true),
					style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip),
				).Children(func() {
					ui.Text(func() string { _ = a.ov.liveRev.Get(); return a.ov.caption.text }).Style(
						style.FontSize(layout.LiveSize), style.FontWeight(style.Weight(layout.LiveWeight)),
						style.TextColor(ovText2), style.SingleLine(true), style.NoShrink(true),
					)
				})
			case 2:
				if !a.ov.caption.hasSpan && a.ov.caption.text != "" {
					a.ov.caption.syncScroll(a.ovLiveBoxWidth(), a.ovTime(), false)
				}
				ui.Row().Style(
					style.Width(func() float32 { _ = a.ov.liveRev.Get(); return a.ovLiveBoxWidth() }),
					style.Height(layout.LineH), style.NoShrink(true),
					style.Align(style.Center), style.Overflow(style.Clip),
				).Label(func() string {
					_ = a.ov.liveRev.Get()
					return a.ov.caption.text
				}).Children(func() {
					ui.Spans(func() []ui.Span {
						_ = a.ov.liveRev.Get()
						return a.ov.caption.spans
					}).Style(
						style.NoWrap(true), style.NoShrink(true), style.FixedLineHeight(layout.LineH),
						ui.LivePose(func() style.Transform {
							_ = a.ov.liveRev.Get()
							return style.Transform{X: a.ov.caption.at}
						}),
					).Label(func() string {
						_ = a.ov.liveRev.Get()
						return a.ov.caption.shown
					})
				})
			}
		})
	})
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
		overlayPillTopRow(s, mode, look)
		switch {
		case hint:
			// What it waits for, centred and dim, until the live text comes.
			ui.Row().Key("ov-wait").Style(style.Width(float32(max(look.w, layout.PillW)-2*layout.LivePadX)), style.Height(layout.LineH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip)).Children(func() {
				ui.Text(text).Style(style.FontSize(layout.LiveSize), style.FontWeight(style.Weight(layout.LiveWeight)), style.TextColor(ovText2), style.SingleLine(true), style.NoShrink(true))
			})
		case text != "":
			look.caption.liveLine(float32(max(look.w, layout.PillW) - 2*layout.LivePadX))
		}
	})
}

func overlayPillTopRow(s session.Snapshot, mode overlayMode, look pillLook) {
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

// noticeFace draws the notice n with the look o, h DIPs high, fit as
// it moves; used by the Settings preview (live is nil).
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
