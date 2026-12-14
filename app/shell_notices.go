package main

// The notifications (the notification centre's, internal/notify), shown
// as a stack of cards at the foot of the sidebar, over the Settings row:
// the newest whole, up to two more peeking under it; × dismisses one and
// the next comes up. The icon rail shows a dot on its Settings icon, which
// then opens the same stack in a popover. There is no status bar: what it
// showed (the services Transcribe uses, the helper) becomes a card while
// something is wrong (setProblem), with the action that fixes it.

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/helper"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// The problems' notifications: one ID each, so a problem shows once.
const (
	problemModels = "problem/models"
	problemHelper = "problem/helper"
)

// linkRestartHelper is the link of the helper's card: its action
// restarts the helper (noticeAction), it is not a deep link.
const linkRestartHelper = "action:restart-helper"

// noticeLayers is how many cards show under the newest, peeking.
const noticeLayers = 2

// noticePosted adds a notification to the centre's snapshot: the sidebar
// shows it at once, the rail as a dot on Settings.
func (a *app) noticePosted(n core.Notification) {
	a.notices = slices.DeleteFunc(a.notices, func(x core.Notification) bool { return x.ID == n.ID })
	a.notices = slices.Insert(a.notices, 0, n)
}

// dismissNotice removes one notification (its card's ×).
func (a *app) dismissNotice(id string) {
	a.notices = slices.DeleteFunc(a.notices, func(n core.Notification) bool { return n.ID == id })
	a.problemSeen(id)
	a.bump()
	notes := a.notes
	a.async(func() { notes.Dismiss(context.Background(), id) })
}

// clearNotices removes them all.
func (a *app) clearNotices() {
	for _, n := range a.notices {
		a.problemSeen(n.ID)
	}
	a.notices = nil
	a.bump()
	a.noticesOpen = false
	notes := a.notes
	a.async(func() { notes.Clear(context.Background()) })
}

// problemSeen keeps a problem's card the user dismissed away, this run,
// while the problem stays the same (setProblem).
func (a *app) problemSeen(id string) {
	code, ok := a.problemCode[id]
	if !ok {
		return
	}
	if a.problemDismissed == nil {
		a.problemDismissed = map[string]string{}
	}
	a.problemDismissed[id] = code
}

// setProblem shows a problem's card (n, under id; code says which form
// of the problem it is), unless the same shows already or the user
// dismissed this form of it this run; nil withdraws it (solved).
func (a *app) setProblem(id, code string, n *core.Notification) {
	i := slices.IndexFunc(a.notices, func(x core.Notification) bool { return x.ID == id })
	if n == nil {
		delete(a.problemDismissed, id)
		delete(a.problemCode, id)
		if i >= 0 {
			a.notices = slices.Delete(a.notices, i, i+1)
			notes := a.notes
			a.async(func() { notes.Dismiss(context.Background(), id) })
		}
		return
	}
	if a.problemCode == nil {
		a.problemCode = map[string]string{}
	}
	a.problemCode[id] = code
	if a.problemDismissed[id] == code {
		return
	}
	if i >= 0 && a.notices[i].Title == n.Title && a.notices[i].Body == n.Body && a.notices[i].Link == n.Link {
		return
	}
	n.ID = id
	a.notes.Post(*n) // noticePosted adds it
}

// checkModels shows a card while no speech model or no language model
// is installed (what the status bar said).
func (a *app) checkModels() {
	if a.notes == nil {
		return
	}
	asrOK := len(a.installed(local.ASR)) > 0
	llmOK := len(a.installed(local.LLM)) > 0
	var n *core.Notification
	code := ""
	switch {
	case !asrOK && !llmOK:
		code = "both"
		n = &core.Notification{Title: i18n.T("No models installed"), Body: i18n.T("Install a speech model and a language model to start.")}
	case !asrOK:
		code = "asr"
		n = &core.Notification{Title: i18n.T("No speech model"), Body: i18n.T("Transcribe, Translate and Rewrite need one to hear you.")}
	case !llmOK:
		code = "llm"
		n = &core.Notification{Title: i18n.T("No language model"), Body: i18n.T("Translate and Rewrite need one; Transcribe types what it hears.")}
	}
	if n != nil {
		n.Severity, n.Link = core.SeverityWarning, modelsPath
	}
	a.setProblem(problemModels, code, n)
}

// checkHelper shows a card while the helper does not run (it crashed,
// is missing or out of date, or did not restart).
func (a *app) checkHelper() {
	if a.notes == nil {
		return
	}
	st := a.helperStatus()
	if st.Reason == helper.FailUpdated {
		// Not the helper's fault: the update's card says what to do.
		a.setProblem(problemHelper, "", nil)
		a.appUpdated() // updates.go
		return
	}
	if st.State != helper.Failed {
		if st.State == helper.Ready {
			a.setProblem(problemHelper, "", nil)
		}
		return
	}
	a.setProblem(problemHelper, string(st.Reason), &core.Notification{Severity: core.SeverityError, Title: uitext.HelperFailText(st),
		Body: i18n.T("Recording and the shortcuts wait for it."), Link: linkRestartHelper})
}

// cardAction runs a card's action: restart the helper, or open its link.
func (a *app) cardAction(n core.Notification) {
	a.noticesOpen = false
	switch n.Link {
	case linkRestartHelper:
		a.restartHelper()
		return
	case linkRelaunch:
		a.relaunch() // updates.go
		return
	case linkInstallUpdate:
		a.installUpdate() // updates.go
		return
	case linkCrashReport:
		a.reportCrash() // crash_report.go
		return
	}
	a.openURL(n.Link)
}

// noticeStack is the cards, newest on top, the next ones peeking under it,
// with a count and Clear all over them when there are more than one.
func (a *app) noticeStack() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	list := a.notices // as this frame shows them: Clear all or × may change a.notices
	if len(list) == 0 {
		return
	}
	layers := min(len(list)-1, noticeLayers)
	step, inset := px(t, 6), px(t, 8)
	ui.Column().Key("notices").Style(s.Gap(px(t, sp1))).Children(func() {
		if len(list) > 1 {
			ui.Row().Style(s.Align(s.Center), s.Padding(0, px(t, 2))).Children(func() {
				ui.Text(i18n.N(len(list), "%d notification", "%d notifications", len(list))).
					Style(s.FontSize(px(t, fsMicro)), s.TextColor(k.Text3), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				b := ui.ButtonBase().Key("notices-clear").Style(
					s.Padding(px(t, 1), px(t, 4)),
					s.Radius(px(t, radiusChip)),
					s.Hover(s.Background(k.Hover)),
				).Label(i18n.T("Clear all"))
				b.Children(func() {
					ui.Text(i18n.T("Clear all")).Style(s.FontSize(px(t, fsMicro)), s.TextColor(k.Text2), s.SingleLine(true))
				})
				b.OnClick(func() {
					a.clearNotices()
					a.bump()
				})
			})
		}
		ui.Column().Children(func() {
			a.noticeCard(list[0])
			// The cards under it: their foot shows, a step lower and
			// narrower each (the bottom of a rounded card, clipped).
			r := px(t, noticeRadius)
			for i := 1; i <= layers; i++ {
				f := float32(i)
				ui.Box().Style(s.Height(step), s.Margin(0, inset*f), s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(step+2*r), s.Radius(r), s.Background(k.Bg), s.BorderWidth(1), s.BorderColor(k.Line), s.Opacity(1-0.15*f))
				})
			}
		})
	})
}

// noticeCard is a notification: its severity's icon, title, one or two
// lines, the action, and × at the top right.
func (a *app) noticeCard(n core.Notification) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ic, col := icons.InfoCircle, k.Text2
	switch n.Severity {
	case core.SeverityError:
		ic, col = icons.DangerCircle, k.Danger
	case core.SeverityWarning:
		ic, col = icons.DangerTriangle, k.Warning
	case core.SeveritySuccess:
		ic, col = icons.CheckCircle, k.Success
	}
	card := ui.Column().Key("notice-"+n.ID).Style(s.Gap(px(t, 2)), s.Padding(px(t, 6), px(t, sp1), px(t, sp2), px(t, sp2)), s.Radius(px(t, noticeRadius)), s.Background(k.Bg), s.BorderWidth(1), s.BorderColor(k.Line), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: s.RGBA(0, 0, 0, 0.06)})).
		Tooltip(i18n.DateTime(n.Time))
	card.Children(func() {
		ui.Row().Style(s.Gap(px(t, 6)), s.Align(s.Start)).Children(func() {
			ui.Icon(ic.Linear).Style(s.Width(px(t, 14)), s.Height(px(t, 14)), s.TextColor(col), s.NoShrink(true), s.Margin(px(t, 3), 0, 0, 0))
			ui.Text(n.Title).Style(s.FontSize(px(t, fsCaption)), s.FontWeight(600), s.MaxLines(2), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0), s.Margin(px(t, 2), 0, 0, 0))
			b := ghostBase().Key("dismiss").Style(s.Width(px(t, 20)), s.Height(px(t, 20)), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Label(i18n.T("Dismiss")).Tooltip(i18n.T("Dismiss"))
			b.Children(func() {
				ui.Icon(icons.Close.Linear).Style(s.Width(px(t, 12)), s.Height(px(t, 12)), s.TextColor(k.Text3))
			})
			b.OnClick(func() {
				a.dismissNotice(n.ID)
				a.bump()
			})
		})
		// Under the title, from its start.
		ui.Column().Style(s.Gap(px(t, 2)), s.Padding(0, px(t, sp1), 0, px(t, 20))).Children(func() {
			if n.Body != "" {
				ui.Text(n.Body).Style(s.FontSize(px(t, fsMicro)), s.TextColor(k.Text2), s.MaxLines(3), s.Ellipsis("…"))
			}
			if n.Link != "" {
				ui.Row().Style(s.Wrap(true), s.GapX(px(t, sp3)), s.Align(s.Center)).Children(func() {
					cardLinkButton("notice-act", cardActionLabel(n.Link)).OnClick(func() {
						if isWebLink(n.Link) { // an announcement's page (announcements.go)
							a.noticesOpen = false
							a.bump()
							a.openWeb(n.Link)
						} else {
							a.cardAction(n)
							a.bump()
						}
					})
					if n.Link == linkCrashReport {
						cardLinkButton("notice-feedback", i18n.T("Send feedback")).OnClick(func() {
							a.crashFeedback() // crash_report.go
							a.bump()
						})
					}
				})
			}
			if n.ID == problemHelper {
				st := a.helperStatus()
				ui.Row().Children(func() { // at the start, as the action above
					a.reportLink(failure{key: string(st.Reason) + "@" + st.Since.UTC().Format(time.RFC3339Nano), title: i18n.T("The helper stopped"),
						code: codeHelper, kind: "helper_" + string(st.Reason), where: "Sidebar › Helper card", message: st.Err, atError: true})
				})
			}
		})
	})
}

// cardLinkButton is a card's action: a link in the accent's ink.
func cardLinkButton(key, label string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	b := ui.ButtonBase().Key(key).Style(
		s.Padding(px(t, 2), 0),
		s.MinWidth(0),
		s.TextColor(k.AccentInk),
		s.Hover(s.Underline(true)),
	).Label(label)
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(px(t, fsMicro)), s.FontWeight(500), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
	})
	return b
}

// noticePopover is the rail's: the same stack, then Settings, which the
// rail's icon opens when there is no notification.
func (a *app) noticePopover(anchor ui.Element) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	openSig := bindSig(a, &a.noticesOpen)
	ui.PopoverBase(anchor, openSig, func(panel ui.Element) {
		// MyGo's popover look, its cards sp2 in: rounded so that their
		// corners are concentric with its own (ui_tokens.go).
		panel.Key("notices-popover").Style(
			a.panelMotion(openSig),
			s.Padding(px(t, noticeInset)),
			s.Radius(px(t, noticeRadius+noticeInset)),
			s.Background(k.Bg),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.18)}),
		)
		a.noticeList()
	}, ui.Placement{Offset: px(t, sp1)}) // sp1 apart from the anchor on either side, as 0.10's top margin was (1.0's margin moves it down)
}

// noticeRadius rounds the notification cards, in the sidebar and in the
// rail's popover; noticeInset is how far they sit in the popover, which
// is rounded noticeRadius+noticeInset (radiusSheet), concentric with them.
const (
	noticeRadius = radiusCard
	noticeInset  = sp2
)

// noticeList is the notices popover's content: the cards, Settings.
func (a *app) noticeList() {
	c := ui.Current()
	t := curTheme(c)
	ui.Column().Style(s.Width(px(t, 260-2*sp1)), s.Gap(px(t, sp2))).Children(func() {
		a.noticeStack()
		ui.Divider()
		b := ghostBase().Key("notices-settings").Style(s.Padding(px(t, 6), px(t, sp2)), s.Gap(px(t, sp2)), s.Justify(s.Start)).Label(i18n.T("Settings"))
		b.Children(func() {
			ui.Icon(icons.Settings.Linear).Style(s.Width(px(t, 16)), s.Height(px(t, 16)), s.TextColor(tok(t).Text2))
			ui.Text(i18n.T("Settings")).Style(s.SingleLine(true), s.Grow(1))
			ui.Text("⌘,").Style(s.FontSize(px(t, fsMicro)), s.TextColor(tok(t).Text3))
		})
		b.OnClick(func() {
			a.noticesOpen = false
			a.navigate("/settings")
		})
	})
}

// cardActionLabel names a card's action by its link.
func cardActionLabel(link string) string {
	switch link {
	case linkRestartHelper:
		return i18n.T("Restart the helper")
	case linkRelaunch:
		return i18n.T("Restart VoxtMini")
	case linkInstallUpdate:
		return i18n.T("Install")
	case linkCrashReport:
		return i18n.T("Report")
	case modelsPath:
		return i18n.T("Open Models")
	}
	if isWebLink(link) {
		return i18n.T("Learn more")
	}
	return i18n.T("Open")
}
