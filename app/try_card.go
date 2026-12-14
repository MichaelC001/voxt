package main

// The Try area: a session started from a page (a feature page, Home, the
// setup guide) whose result stays on it instead of going to the app in
// front, with its recording, its notice and its result's timings.

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// ---- Try it ----

// trySessionOf reports whether the current session is a try of feature.
func (a *app) trySessionOf(feature string) bool {
	s := a.sess
	return s.ID != "" && s.Try && s.Kind == featureKind(feature)
}

// tryIntro is what a feature's Try area says before a try: its shortcut
// (pressed while VoxtMini is in front, it starts a try here) or Start.
func (a *app) tryIntro(feature string) string {
	keys := a.featureKeys(feature)
	switch feature {
	case hotkey.Translate:
		if keys != "" {
			return i18n.T("Press %s or Start and speak: the translation shows only here.", keys)
		}
		return i18n.T("Press Start and speak: the translation shows only here.")
	case hotkey.Rewrite:
		if keys != "" {
			return i18n.T("Press %s or Start and say what to write: the answer shows only here.", keys)
		}
		return i18n.T("Press Start and say what to write: the answer shows only here.")
	}
	if keys != "" {
		return i18n.T("Press %s or Start and speak: the result shows only here.", keys)
	}
	return i18n.T("Press Start and speak: the result shows only here.")
}

func (a *app) featureTry(feature string) {
	u := a.fui(feature)
	sectionTitle(i18n.T("Try it"))
	a.tryCard(tryOpts{
		prefix: uitext.FeaturePrefix(feature), feature: feature, mine: a.trySessionOf(feature),
		intro: a.tryIntro(feature), block: &u.block,
		start: func() *sessionNotice { _, n := a.startTry(featureKind(feature)); return n },
	})
}

// tryOpts describe a Try card: a feature page's, Home's, a step of the
// setup guide's.
type tryOpts struct {
	prefix  string // keys its controls
	feature string // what Start tries
	// mine: the current session is this card's try (its id, for the
	// setup guide: a late or another place's session never shows).
	mine  bool
	intro string // before a try
	// block is why Start (or the shortcut) did not start, nil for
	// nothing; start starts a try and says why not.
	block **sessionNotice
	start func() *sessionNotice
}

// tryCard is a Try area: Start, the try while it records and works, its
// result, why it did not start.
func (a *app) tryCard(o tryOpts) {
	c := ui.Current()
	t := curTheme(c)
	p := o.prefix
	s := a.sess
	try := o.mine
	clear := func() { *o.block = nil }
	card().Children(func() {
		switch {
		case try && s.State == session.Recording:
			a.tryRecording(p, s)
			return
		case try && s.State.Live():
			ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
				ui.Spinner().Style(style.Width(px(t, 16)), style.Height(px(t, 16)))
				ui.Text(uitext.WorkingText(s)).Style(style.Grow(1), style.MinWidth(0))
				ghostButton(i18n.T("Cancel")).OnClick(func() {
					a.cancelSession()
				})
			})
			// The draft streams in: it follows liveRev alone (live.go).
			ui.Dynamic(func() {
				_ = a.liveRev.Get()
				s := a.sess
				if d := strings.TrimSpace(s.Draft); d != "" && s.State == session.Composing {
					fillCard().Style(style.Padding(px(t, sp3))).Children(func() {
						ui.Text(d).Selectable()
					})
				}
			})
			return
		}
		if try && s.State.Ended() {
			a.tryEnded(p, s, clear)
		} else if o.intro != "" {
			caption(o.intro)
		}
		if n := *o.block; n != nil {
			notice(p+"-try-block", noticeError, n.text, n.more, a.noticeButton(p+"-try-block-action", n.action, clear), clear)
		}
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.Wrap(true)).Children(func() {
			label := i18n.T("Start")
			if try && s.State.Ended() {
				label = i18n.T("Try again")
			}
			busy := s.State.Live()
			recordButton(label).Key(p + "-try-start").Label(i18n.T("Start a try")).Disabled(busy).OnClick(func() {
				*o.block = o.start()
				a.bump()
			})
			if busy {
				if s.Kind == store.KindTranscribe {
					caption(i18n.T("A transcription is running."))
				} else {
					caption(i18n.T("Another session is running."))
				}
			}
		})
	})
}

// noticeButton is a notice's action button, nil for none; clear hides
// the notice.
func (a *app) noticeButton(key, action string, clear func()) func() {
	label := noticeActionLabel(action)
	if label == "" {
		return nil
	}
	return func() {
		ui.Button(label).Key(key).OnClick(func() {
			clear()
			a.noticeAction(action)
		})
	}
}

// tryRecording is the Try area while it records: the levels, the time,
// the live text, Stop and Cancel.
func (a *app) tryRecording(p string, s session.Snapshot) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	// The levels, the time and the live text follow liveRev alone
	// (live.go): the window is not made anew for them.
	ui.Row().Style(style.Gap(px(t, sp3)), style.Align(style.Center)).Children(func() {
		ui.Icon(kindIcon(s.Kind).Bold).Style(style.Width(px(t, 18)), style.Height(px(t, 18)), style.TextColor(k.Record), style.NoShrink(true))
		ui.Dynamic(func() {
			_ = a.liveRev.Get()
			s := a.sess
			levelBars(s.Levels, !s.HeardAt.IsZero())
		})
		ui.Text(func() string {
			_ = a.liveRev.Get()
			return clock(a.sess.Elapsed(time.Now()))
		}).Style(style.FontSize(px(t, fsCaption)), style.Font("monospace"), style.TextColor(k.Text2), style.NoShrink(true))
		// The time moves on by itself, four times a second.
		ui.Dynamic(func() {
			_ = a.liveRev.Get()
			a.tickWhile(250*time.Millisecond, !a.winAway && a.sess.State == session.Recording)
		})
	})
	ui.Dynamic(func() {
		_ = a.liveRev.Get()
		live := strings.TrimSpace(a.sess.Partial)
		if live == "" {
			caption(i18n.T("Listening…"))
		} else {
			ui.Text(live).Style(style.MaxLines(4), style.Ellipsis("…"))
		}
	})
	ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
		recordButton(i18n.T("Stop")).Label(i18n.T("Stop recording")).OnClick(func() {
			a.stopSession()
		})
		ghostButton(i18n.T("Cancel")).OnClick(func() {
			a.cancelSession()
		})
	})
}

// levelBars draws the input levels as session.Bars bars, newest on the
// right, in the recording colour once the microphone is heard.
func levelBars(levels []float64, heard bool) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ui.Row().Key("tr-wave").Style(style.Grow(1), style.MinWidth(0), style.Height(px(t, 24)), style.Gap(px(t, 3)), style.Align(style.Center)).Label(i18n.T("Input level")).Children(func() {
		pad := session.Bars - len(levels)
		col := k.Record
		if !heard {
			col = k.G[5]
		}
		for i := range session.Bars {
			v := 0.0
			if i >= pad {
				v = levels[i-pad]
			}
			ui.Box().Style(style.Width(px(t, 3)), style.Height(px(t, float32(3+min(max(v, 0), 1)*21))), style.Radius(px(t, radiusPill)), style.Background(col))
		}
	})
}

// tryEnded is a finished try: its result (or why there is none), what
// was recognised, the stage times and Copy.
func (a *app) tryEnded(p string, s session.Snapshot, clear func()) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	switch s.State {
	case session.Cancelled:
		caption(i18n.T("Cancelled."))
		return
	case session.Failed:
		if s.Problem != nil {
			text, more, action := sessionProblemText(s.Problem)
			if text != "" {
				btn := a.noticeButton(p+"-try-failed-action", action, clear)
				f := failure{key: s.ID, title: i18n.T("The try failed"), code: codeTry, kind: "session_" + s.Problem.Code,
					where: tryWhere(p, s.Kind), message: errText(s.Problem.Err)}
				notice(p+"-try-failed", noticeError, text, more, func() {
					a.reportLink(f)
					if btn != nil {
						btn()
					}
				}, nil)
				return
			}
		}
		caption(i18n.T("Nothing was heard."))
		return
	}
	if pr := s.Problem; pr != nil {
		if text, more, action := sessionProblemText(pr); text != "" {
			notice(p+"-try-warn", noticeWarn, text, more, a.noticeButton(p+"-try-warn-action", action, clear), nil)
		}
	}
	ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
		ui.Text(i18n.T("Result")).Style(style.FontSize(px(t, fsCaption)), style.FontWeight(600), style.TextColor(k.Text2), style.Grow(1))
		ghostIconButton(icons.Copy, i18n.T("Copy")).Key("try-copy").Label(i18n.T("Copy the result")).Disabled(s.Result == "").OnClick(func() {
			c.WriteClipboard(s.Result)
			a.toast(i18n.T("Copied"))
		})
	})
	fillCard().Style(style.Padding(px(t, sp3))).Children(func() {
		ui.Text(s.Result).Selectable()
	})
	if raw := strings.TrimSpace(s.Raw); raw != "" && raw != strings.TrimSpace(s.Result) {
		title := i18n.T("As recognised")
		if s.Kind == store.KindRewrite {
			title = i18n.T("Your instruction")
		}
		ui.Column().Style(style.Gap(px(t, 4))).Children(func() {
			ui.Text(title).Style(style.FontSize(px(t, fsCaption)), style.FontWeight(600), style.TextColor(k.Text2))
			ui.Text(raw).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2)).Selectable()
		})
	}
	if line := uitext.TimingsText(s); line != "" {
		caption(line)
	}
}

// tryWhere is where a Try card is, for its failure's report: Home, the
// setup guide or a feature's page.
func tryWhere(prefix string, kind store.Kind) string {
	page := map[store.Kind]string{store.KindTranslate: "Translate", store.KindRewrite: "Rewrite"}[kind]
	if page == "" {
		page = "Transcribe"
	}
	switch {
	case prefix == "home":
		return "Home › Try"
	case strings.HasPrefix(prefix, "ob-"):
		return "Setup guide › " + page + " › Try"
	}
	return page + " › Try"
}
