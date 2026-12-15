package main

// The answer card's language menu (10-15, second round): the target
// languages in VoxtMini's own dropdown, not the system's menu. The card's
// window is as large as the card (overlay.go), far too small for the list,
// and growing it would move the card's material in a transaction of its
// own (a frame of the wrong shape); so the list is a window of its own, a
// non-activating floating one like the card's: it never takes the app in
// front's focus, and the card does not move or change while it shows.
//
// It opens from the language capsule: above the card when the overlay
// sits at the bottom of the screen (there is no room under it), under the
// capsule, over the card, when it sits at the top; its right edge under
// the capsule's. A language closes it and translates the card's text
// again; so do the capsule again, Escape (before the card), any of the
// card's other actions, the card going, and another app coming to the
// front.

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/overlay/layout"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// Sizes of the language menu, in DIPs.
const (
	ovLangW      = 200
	ovLangRowH   = 30
	ovLangPad    = 6   // around the rows
	ovLangMaxH   = 336 // then it scrolls
	ovLangGap    = 6   // from the capsule
	ovLangRadius = radiusPopover
)

// langMenuState is the language menu's window.
type langMenuState struct {
	win   *mygo.Window
	rev   *ui.Signal[uint64]
	shown bool
	// frame is the window's, in screen DIPs (the list and the shadow's
	// margin around it).
	frame  mygo.Rectangle
	scroll *ui.ScrollState
}

func (m *langMenuState) revSig() *ui.Signal[uint64] {
	if m.rev == nil {
		m.rev = ui.NewSignal[uint64](0)
	}
	return m.rev
}

func (m *langMenuState) scrollState() *ui.ScrollState {
	if m.scroll == nil {
		m.scroll = ui.NewScrollState()
	}
	return m.scroll
}

// langMenuWanted says whether the menu shows: the card shows, offers
// another language, and the capsule opened it.
func (a *app) langMenuWanted() bool {
	return a.answer.langOpen && a.ov.shown && a.ov.mode == ovAnswer && a.cardNow().canLang
}

// langMenuHeight is the list's height: all the languages, up to
// ovLangMaxH.
func langMenuHeight() int {
	return min(len(compose.TargetLanguages)*ovLangRowH+2*ovLangPad, ovLangMaxH)
}

// langMenuFrame is the menu window's frame for the card's window frame
// card, the overlay at the top or the bottom of the screen: right under
// the capsule's right edge (the card's header ends with Insert, Copy and
// Close, then the capsule), above the card or under the capsule.
func langMenuFrame(card mygo.Rectangle, top bool) mygo.Rectangle {
	faceX, faceY := card.X+layout.Pad, card.Y+layout.Pad
	capRight := faceX + layout.AnswerW - layout.CardPadX - 3*layout.CardBtn - 3*layout.CardHeadGap
	h := langMenuHeight()
	x := capRight - ovLangW
	y := faceY - ovLangGap - h // above the card's top edge, over the capsule
	if top {
		y = faceY + layout.CardPadTop + layout.CardHeadH + ovLangGap
	}
	return mygo.Rectangle{X: x - layout.Pad, Y: y - layout.Pad, Width: ovLangW + 2*layout.Pad, Height: h + 2*layout.Pad}
}

// toggleLangMenu opens or closes the language menu (the capsule).
func (a *app) toggleLangMenu() {
	a.answer.langOpen = !a.answer.langOpen
	a.syncLangMenu()
	if a.ov.mode == ovAnswer {
		a.publishOverlayUpdate()
	}
}

// closeLangMenu closes the language menu, if it shows.
func (a *app) closeLangMenu() {
	if a.answer.langOpen {
		a.answer.langOpen = false
		a.syncLangMenu()
		if a.ov.mode == ovAnswer {
			a.publishOverlayUpdate()
		}
	}
}

// syncLangMenu shows, places or hides the language menu after a change of
// the card, its place or the menu's state. Main thread.
func (a *app) syncLangMenu() {
	m := &a.ov.lang
	if !a.langMenuWanted() {
		if !a.ov.shown || a.ov.mode != ovAnswer {
			a.answer.langOpen = false
		}
		if m.shown {
			m.shown = false
			if m.win != nil {
				m.win.Hide()
			}
		}
		return
	}
	// By the card where it rests: while it moves, the window is its room
	// (overlay_motion.go).
	frame := langMenuFrame(layout.Frame(a.ov.area, a.prefs.Overlay, a.ov.w, a.ov.h), a.prefs.Overlay.Position == "top")
	moved := frame != m.frame || !m.shown
	m.frame = frame
	if !m.shown {
		// Scrolled to the chosen language.
		m.scrollState().ScrollTo(0, float32(max(0, langIndex(a.cardNow().lang)*ovLangRowH-langMenuHeight()/2)))
	}
	m.shown = true
	rev := m.revSig()
	rev.Set(rev.Peek() + 1)
	if !a.overlayNative() {
		return // tests: the state is enough
	}
	if m.win == nil {
		m.win = mygo.NewWindow(floatingWindowOptions("VoxtMini languages", frame.Width, frame.Height, hudContent(a.langMenuView)))
	}
	if moved {
		m.win.SetContentBounds(frame)
	}
	showFloating(m.win, frame.X, frame.Y)
}

// closeLangWindow destroys the menu's window (quit).
func (a *app) closeLangWindow() {
	if a.ov.lang.win != nil {
		a.ov.lang.win.Destroy()
		a.ov.lang.win = nil
	}
	a.ov.lang.shown = false
}

// langIndex is code's place among the target languages (0 when it is not
// one of them).
func langIndex(code string) int {
	for i, c := range compose.TargetLanguages {
		if c == code {
			return i
		}
	}
	return 0
}

// langMenuView is the menu window's content: the list, in the overlay's
// dark look (the app's dropdown: rows of 30, a check by the chosen one,
// the row under the pointer lit), with the shadow's margin around it.
func (a *app) langMenuView() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	rev := a.ov.lang.revSig()
	st := a.ov.lang.scrollState()
	ui.Themed(overlayTheme()).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent), s.Padding(layout.Pad)).Children(func() {
		ui.Dynamic(func() {
			_ = rev.Get()
			cur := a.cardNow().lang
			ui.Column().Key("ov-lang-face").Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(ovLangRadius), s.Background(s.RGBA(30, 30, 34, 0.98)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.12)), s.Shadow(s.BoxShadow{X: 0, Y: layout.ShadowY, Blur: layout.ShadowBlur, Spread: 0, Color: s.RGBA(0, 0, 0, layout.ShadowA)})).
				Label(i18n.T("Translate into")).Children(func() {
				ui.ScrollView().Key("ov-lang-scroll").Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(st).Children(func() {
					ui.Column().Style(s.Padding(ovLangPad - layout.Border)).Children(func() {
						for _, code := range compose.TargetLanguages {
							a.langMenuRow(code, code == cur)
						}
					})
				})
			})
		})
	})
}

// langMenuRow is one language: its name, a check when it is the card's.
func (a *app) langMenuRow(code string, chosen bool) {
	c := ui.Current()
	name := uitext.TargetLanguageLabel(code)
	b := ui.ButtonBase().Key("ov-lang-"+code).Style(
		s.Height(ovLangRowH), s.Padding(0, 10),
		s.Radius(nestedRadius(ovLangRadius, ovLangPad)),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
	).Label(name).Checked(chosen)
	b.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.TextColor(s.RGBA(255, 255, 255, 0.92)), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
			if chosen {
				ui.Icon(icons.Check.Linear).Style(s.Width(14), s.Height(14), s.TextColor(tok(curTheme(c)).Accent), s.NoShrink(true))
			}
		})
	}).OnClick(func() {
		a.chooseLanguage(code)
	})
}

// chooseLanguage is a language chosen in the menu: it closes, and the
// card's text is translated again into it (the same language: nothing).
func (a *app) chooseLanguage(code string) {
	a.closeLangMenu()
	if code != a.cardNow().lang {
		a.retryAnswer(code)
	}
}
