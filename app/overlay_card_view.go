package main

// The answer card's view (overlay_card.go): its header with the actions,
// the language capsule, the waveform of a follow-up, the text or a
// conversation's bubbles, and the line under them.

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/deliver"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// overlayCard is the answer card's content, in the face.
func (a *app) overlayCard() {
	cardFace{v: a.cardNow(), h: a.ov.h, top: a.prefs.Overlay.Position == "top", motion: a.overlayMotion(), phase: a.overlayPhase(), live: a}.view()
}

// cardFace is the answer card as it draws: v, h DIPs high, the overlay
// at the top or not, moving at phase seconds. live is the app whose card
// it is; nil for the settings' preview (settings_overlay_preview.go),
// whose card does nothing.
type cardFace struct {
	v      cardView
	h      int
	top    bool
	motion bool
	phase  float64
	live   *app
}

// view is the card's content, in the face.
func (f cardFace) view() {
	c := ui.Current()
	v := f.v
	msgH := 0
	if v.msg != "" {
		msgH = layout.CardMsgGap + layout.CardMsgH
	}
	bodyH := float32(max(f.h-layout.CardChrome-msgH, 0))
	// The border takes layout.Border of the padding (MyGo's border box).
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(layout.CardPadTop-layout.Border, layout.CardPadX-layout.Border, layout.CardPadY-layout.Border)).Children(func() {
		ui.Row().Style(s.Height(layout.CardHeadH), s.NoShrink(true), s.Gap(layout.CardHeadGap), s.Align(s.Center)).Children(func() {
			f.header()
		})
		ui.Box().Style(s.Height(1), s.NoShrink(true), s.Margin(layout.CardRuleTop, 0, 0, 0), s.Background(ovCardRule))
		f.body(bodyH)
		if v.msg != "" {
			ui.Row().Style(s.Height(layout.CardMsgH), s.NoShrink(true), s.Margin(layout.CardMsgGap, 0, 0, 0), s.Gap(6), s.Align(s.Center)).Label(v.msg).Children(func() {
				ic, col := icons.InfoCircle, ovText2
				if v.failed != nil {
					ic, col = icons.DangerCircle, tok(curTheme(c)).Danger
				}
				ui.Icon(ic.Linear).Style(s.Width(12), s.Height(12), s.TextColor(col), s.NoShrink(true))
				ui.Text(v.msg).Style(s.FontSize(12), s.TextColor(ovText2), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).Tooltip(v.msg)
			})
		}
	})
}

// header is the card's header: what it is, then what it offers.
func (f cardFace) header() {
	c := ui.Current()
	v, a := f.v, f.live
	// Voxt's: one answer icon for every single result, the microphone over
	// a conversation (its waveform beside it).
	ic := icons.VoxtAnswer
	if v.conversation {
		ic = icons.VoxtTranscribe
	}
	ui.Icon(ic.Bold).Style(s.Width(layout.CardIcon), s.Height(layout.CardIcon), s.TextColor(s.RGB(255, 255, 255)), s.Opacity(ovCardIconA(v)), s.NoShrink(true)).Label(uitext.KindTitle(v.kind))
	if v.conversation {
		// Voxt's: a small waveform in the title's place, moving while a
		// follow-up records. Isolate it on tickRev so ticks never rebuild
		// the card or its ScrollView.
		if a != nil {
			ui.Dynamic(func() {
				_ = a.ov.tickRev.Get()
				cardWave(a.cardNow(), a.overlayMotion(), a.overlayPhase())
			})
		} else {
			cardWave(v, f.motion, f.phase)
		}
		ui.Spacer()
	} else {
		ui.Text(v.title).Style(s.FontSize(layout.CardTitleSize), s.FontWeight(600), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		if v.busy {
			// Voxt's spinner: an arc turning once in 0.9 s, 88 %.
			spin := ui.Icon(icons.VoxtSpinner.Linear).Style(
				s.Width(12), s.Height(12),
				s.TextColor(s.RGBA(255, 255, 255, 0.88)),
				s.NoShrink(true),
			).Label(i18n.T("Translating…"))
			if a != nil {
				spin.Style(ui.LivePose(func() s.Transform {
					_ = a.ov.tickRev.Get()
					return s.Transform{Rotate: float32(math.Mod(a.overlayPhase()*400, 360))}
				}))
			} else {
				spin.Style(s.Rotate(float32(math.Mod(f.phase*400, 360))))
			}
		}
		ui.Box().Style(s.Grow(1), s.MinWidth(0)) // Voxt's Spacer(minLength: 12): the gap
	}
	if v.kind == store.KindTranslate && v.failed == nil {
		f.language()
	}
	switch {
	case v.canStop:
		cardCapsule("ov-card-stop", i18n.T("Done"), i18n.T("Stop recording the follow-up"), func() {
			if a != nil {
				a.closeLangMenu()
				a.stopSession()
			}
		})
	case v.canFollowUp:
		tip := i18n.T("Follow up by voice (Space)")
		if v.follow != "" {
			tip = i18n.T("Follow up by voice (Space or %s)", v.follow)
		}
		cardCapsule("ov-card-continue", i18n.T("Continue"), tip, func() {
			if a != nil {
				a.closeLangMenu()
				a.followUpAnswer("")
			}
		})
	case v.canRetry:
		cardCapsule("ov-card-retry", i18n.T("Try again"), "", func() {
			if a != nil {
				a.closeLangMenu()
				a.retryAnswer("")
			}
		})
	}
	if v.failed == nil {
		tip := i18n.T("Insert into %s", cmpOr(v.target, i18n.T("the app")))
		if v.why != "" {
			tip = v.why
		}
		cardIconButton("ov-card-insert", i18n.T("Insert"), tip, icons.Pen, v.canInsert, func() {
			if a != nil {
				a.closeLangMenu()
				a.insertAnswer()
			}
		})
		copyIcon, copyLabel := icons.Copy, i18n.T("Copy")
		if v.copied {
			copyIcon, copyLabel = icons.CopyCheck, i18n.T("Copied")
		}
		cardIconButton("ov-card-copy", copyLabel, copyLabel, copyIcon, v.canCopy, func() {
			if a != nil {
				a.closeLangMenu()
				a.copyAnswer(c.WriteClipboard)
			}
		})
	}
	cardIconButton("ov-card-close", i18n.T("Close"), "", icons.Close, true, func() {
		if a != nil {
			a.closeAnswer()
		}
	})
}

// ovCardIconA is how opaque the card's icon is: Voxt's microphone over a
// conversation at 92 %, its answer icon whole (its bubble is dim itself).
func ovCardIconA(v cardView) float32 {
	if v.conversation {
		return 0.92
	}
	return 1
}

// cardSpinning says whether the card shows a spinner (it turns).
func (v cardView) spinning() bool { return !v.conversation && v.busy }

// cardIconButton is one of the header's round buttons (Voxt's
// AnswerHeaderActionButton): 24, white 8 % (16 % and a hairline under
// the pointer); dim when it cannot.
func cardIconButton(key, label, tip string, icon icons.Icon, enabled bool, onClick func()) {
	bg := s.RGBA(255, 255, 255, 0.08)
	if !enabled {
		bg = s.RGBA(255, 255, 255, 0.04)
	}
	b := ui.ButtonBase().Key(key).Style(
		s.Width(layout.CardBtn), s.Height(layout.CardBtn),
		s.Radius(radiusPill),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(bg),
		s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0)),
	).Label(label).Disabled(!enabled)
	if enabled {
		b.Style(s.Hover(s.Of(s.Background(s.RGBA(255, 255, 255, 0.16)), s.BorderColor(s.RGBA(255, 255, 255, 0.18)))))
	}
	if tip != "" {
		b.Tooltip(tip)
	}
	alpha := float32(0.92)
	if !enabled {
		alpha = 0.42 * 0.92
	}
	b.Children(func() {
		ui.Icon(icon.Linear).Style(s.Width(layout.CardBtnIcon), s.Height(layout.CardBtnIcon), s.TextColor(s.RGBA(255, 255, 255, alpha)))
	}).OnClick(onClick)
}

// cardCapsule is the header's text button (Voxt's AnswerContinueButton):
// 24 high, 11 semibold.
func cardCapsule(key, label, tip string, onClick func()) {
	b := ui.ButtonBase().Key(key).Style(
		s.Height(layout.CardBtn),
		s.Padding(0, 10-layout.Border),
		s.Radius(radiusPill),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.RGBA(255, 255, 255, 0.08)),
		s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.1)),
		s.Hover(s.Of(s.Background(s.RGBA(255, 255, 255, 0.16)), s.BorderColor(s.RGBA(255, 255, 255, 0.18)))),
	).Label(label)
	if tip != "" {
		b.Tooltip(tip)
	}
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(s.RGBA(255, 255, 255, 0.94)), s.SingleLine(true))
	}).OnClick(onClick)
}

// language is Translate's target in the card (Voxt's capsule): its
// name and a chevron; a click opens our own menu of the languages
// (overlay_lang.go), where another translates the card's text again,
// into the card.
func (f cardFace) language() {
	c := ui.Current()
	v, a := f.v, f.live
	open := a != nil && a.answer.langOpen && v.canLang
	line, bg := s.RGBA(255, 255, 255, 0.12), s.RGBA(255, 255, 255, 0.08)
	if open {
		line, bg = tok(curTheme(c)).Accent.Alpha(0.5), s.RGBA(255, 255, 255, 0.14)
	}
	b := ui.ButtonBase().Key("ov-card-lang").Style(
		s.Height(layout.CardBtn), s.Padding(0, 10-layout.Border), s.Radius(radiusPill), s.NoShrink(true),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(line),
	).Label(i18n.T("Translate into")).Disabled(!v.canLang).Checked(open)
	if v.canLang && !open {
		b.Style(s.Hover(s.BorderColor(tok(curTheme(c)).Accent.Alpha(0.28))))
	}
	alpha := float32(1)
	if !v.canLang && !v.busy {
		alpha = 0.6
	}
	chevron := icons.AltArrowDown
	if open && !f.top {
		chevron = icons.AltArrowUp // it opens upward
	}
	b.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(uitext.TargetLanguageLabel(v.lang)).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(s.RGBA(255, 255, 255, 0.92*alpha)), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(layout.CardLangMaxW), s.MinWidth(0))
			ui.Icon(chevron.Bold).Style(s.Width(10), s.Height(10), s.TextColor(s.RGBA(255, 255, 255, 0.72*alpha)), s.NoShrink(true))
		})
	}).OnClick(func() {
		if a != nil {
			a.toggleLangMenu()
		}
	})
}

// cardWave is a conversation's waveform (Voxt's AnswerConversationWaveView:
// its 16 bars at 0.84 × 0.82), 96 wide: the levels while a follow-up
// records, a quiet pattern otherwise.
func cardWave(v cardView, motion bool, phase float64) {
	const sx, sy = 0.84, 0.82
	bars := layout.WaveBars(v.levels)
	quiet := [...]float32{3.2, 3.9, 4.6, 5.1, 4.2, 3.5, 4.4, 4.9}
	label := i18n.T("Input level")
	ui.Row().Key("ov-card-wave").Style(s.Width(layout.CardWaveW), s.Height(layout.CardIcon), s.NoShrink(true), s.Gap(layout.WaveBarGap*sx), s.Align(s.Center)).Label(label).Children(func() {
		for i, lv := range bars {
			h := quiet[i%len(quiet)] * sy
			if v.recording && v.heard {
				h = (layout.WaveBarMinH + (layout.WaveBarMaxH-layout.WaveBarMinH)*float32(lv)) * sy
				if motion {
					h += float32(layout.WaveIdle(i, lv, phase)) * sy
				}
			}
			ui.Box().Style(s.Width(layout.WaveBarW*sx), s.Height(h), s.Radius(layout.WaveBarR), ui.GradientFill(ui.LinearGradient{From: s.RGBA(255, 255, 255, 0.98), To: s.RGBA(255, 255, 255, 0.8), Angle: 180}), s.NoShrink(true))
		}
	})
}

// body is the card's text, bodyH high: it scrolls past that. A
// conversation follows its newest turn while it shows the end. The
// preview's does not keep its scroll.
func (f cardFace) body(bodyH float32) {
	v, a := f.v, f.live
	blocks := func() {
		ui.Column().Style(s.Padding(0, layout.CardInset, 0, 0)).Children(func() {
			for _, b := range cardBlocks(v) {
				f.block(b)
			}
		})
	}
	if a == nil {
		ui.ScrollView().Key("ov-card-body").Style(s.Height(bodyH), s.NoShrink(true), s.Margin(layout.CardRuleGap, 0, 0, 0)).Children(blocks)
		return
	}
	if a.ov.cardScroll == nil {
		a.ov.cardScroll = ui.NewScrollState()
	}
	st := a.ov.cardScroll
	key := a.answer.id + "/" + a.sess.ID
	if v.conversation {
		key = a.answer.id + "/conversation"
	}
	if key != a.ov.cardScrollKey {
		a.ov.cardScrollKey = key
		if v.conversation {
			st.ScrollTo(0, math.MaxFloat32)
		} else {
			st.ScrollTo(0, 0)
		}
	} else if v.conversation && st.Y() >= st.MaxY()-2 {
		st.ScrollTo(0, math.MaxFloat32)
	}
	msgH := 0
	if v.msg != "" {
		msgH = layout.CardMsgGap + layout.CardMsgH
	}
	ui.ScrollView().Key("ov-card-body").Style(
		s.Height(func() float32 {
			_ = a.ov.frameRev.Get()
			return float32(max(a.ov.h-layout.CardChrome-msgH, 0))
		}),
		s.NoShrink(true), s.Margin(layout.CardRuleGap, 0, 0, 0),
	).TrackScroll(st).Children(blocks)
}

// block draws one piece of the card's text.
func (f cardFace) block(b cardBlock) {
	c := ui.Current()
	switch {
	case b.bubble:
		f.bubble(b)
	case b.problem:
		ui.Row().Style(s.Gap(layout.ProblemGap), s.Align(s.Start), s.Margin(b.gap, 0, 0, 0)).Children(func() {
			ui.Icon(icons.DangerCircle.Bold).Style(s.Width(layout.ProblemIcon), s.Height(layout.ProblemIcon), s.TextColor(tok(curTheme(c)).Danger), s.NoShrink(true))
			ui.Text(b.text.text).Style(s.FontSize(b.text.size), s.FontWeight(s.Weight(b.text.weight)), s.TextColor(b.color), s.Grow(1), s.MinWidth(0))
		})
	default:
		t := ui.Text(b.text.text).Style(s.FontSize(b.text.size), s.TextColor(b.color), s.Margin(b.gap, 0, 0, 0))
		if b.text.weight != 0 {
			t.Style(s.FontWeight(s.Weight(b.text.weight)))
		}
		if b.selectable {
			t.Selectable()
		}
	}
}

// bubble is a conversation's turn (Voxt's
// RewriteConversationBubble): 340 wide, the user's on the right; an
// answer shows Copy under the pointer.
func (f cardFace) bubble(b cardBlock) {
	c := ui.Current()
	a := f.live
	justify := s.Start
	bg, line := s.RGBA(255, 255, 255, 0.06), s.RGBA(255, 255, 255, 0.08)
	titleA, textA := float32(0.64), float32(0.92)
	if b.user {
		justify, bg, line, titleA = s.End, s.RGBA(255, 255, 255, 0.1), s.RGBA(255, 255, 255, 0.12), 0.7
	}
	if b.live {
		textA = 0.84
		if !b.user {
			titleA = 0.54
		}
	}
	ui.Row().Style(s.Justify(justify), s.Margin(b.gap, 0, 0, 0)).Children(func() {
		col := ui.Column().Key("bubble").Style(s.Width(layout.BubbleW), s.NoShrink(true), s.Padding(layout.BubblePadY-layout.Border, layout.BubblePadX-layout.Border), s.Gap(layout.BubbleTitleGap), s.Radius(layout.BubbleRadius), s.Background(bg), s.BorderWidth(1), s.BorderColor(line))
		if b.user {
			col.Style(s.Align(s.End))
		}
		canCopy := a != nil && !b.user && !b.live
		hoverSig := ui.NewSignal(false)
		if canCopy {
			col.OnHover(func(in bool) { hoverSig.Set(in) })
		}
		col.Children(func() {
			if b.title.text != "" {
				ui.Text(b.title.text).Style(s.FontSize(layout.BubbleTitleSize), s.FontWeight(600), s.TextColor(s.RGBA(255, 255, 255, titleA)), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(layout.BubbleW-2*layout.BubblePadX))
			}
			var t ui.Element
			if a != nil && b.live {
				user := b.user
				t = ui.Text(func() string {
					_ = a.ov.liveRev.Get()
					return a.cardLiveText(user)
				})
			} else {
				t = ui.Text(b.text.text)
			}
			t.Style(s.FontSize(layout.BubbleTextSize), s.FontWeight(500), s.TextColor(s.RGBA(255, 255, 255, textA)))
			if b.user {
				t.Style(s.TextAlign(s.End))
			}
			if !b.live {
				t.Selectable()
			}
			if canCopy {
				ui.Show(hoverSig, func() {
					copied := a.ov.bubbleCopied == b.text.text
					label, ic := i18n.T("Copy"), icons.Copy
					if copied {
						label, ic = i18n.T("Copied"), icons.CopyCheck
					}
					cb := ui.ButtonBase().Key("copy").Style(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Height(22), s.Padding(0, 8-layout.Border), s.Radius(radiusPill), s.Background(s.RGBA(0, 0, 0, 0.74)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.12))).Label(label)
					cb.Children(func() {
						ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
							ui.Icon(ic.Linear).Style(s.Width(12), s.Height(12), s.TextColor(s.RGBA(255, 255, 255, 0.94)))
							ui.Text(label).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(s.RGBA(255, 255, 255, 0.94)), s.SingleLine(true))
						})
					}).OnClick(func() {
						a.copyBubble(c.WriteClipboard, b)
					})
				})
			}
		})
	})
}

// bubbleMark is how long a bubble's Copy shows its mark (Voxt's).
const bubbleMark = 1200 * time.Millisecond

// copyBubble copies an answer's bubble: its title, a blank line, its
// text (Voxt's).
func (a *app) copyBubble(copyText func(string), b cardBlock) {
	text := b.text.text
	if b.title.text != "" {
		text = b.title.text + "\n\n" + text
	}
	copyText(deliver.Sanitize(text))
	a.ov.bubbleCopied = b.text.text
	a.ov.bubbleSeq++
	seq := a.ov.bubbleSeq
	a.publishOverlayUpdate()
	a.later(bubbleMark, func() {
		if a.ov.bubbleSeq == seq {
			a.ov.bubbleCopied = ""
			a.publishOverlayUpdate()
		}
	})
}
