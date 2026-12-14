package main

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// settingsDialog is Settings (⌘,): a dialog over the page, its sections
// in a column on the left (AudioSmith 0.3: Typeless-style).
func (a *app) settingsDialog() {
	c := ui.Current()
	if !a.settingsOpen {
		a.fades.settings.reset()
		a.fades.settingsTab.reset()
		return
	}
	sections := settingsSections()
	t := c.Theme()
	k := tok(t)
	size := c.Size()
	dw := func() float32 { sz := size.Get(); w, _ := settingsDialogSize(t, sz.Width, sz.Height); return w }
	dh := func() float32 { sz := size.Get(); _, h := settingsDialogSize(t, sz.Width, sz.Height); return h }
	openSig := bindSig(a, &a.settingsOpen)
	ui.Watch(openSig.Get, func(v, _ bool) {
		if !v && a.settingsOpen {
			a.settingsOpen = false
			a.bump()
		}
	})
	a.dialogOverlay("settings-dialog", openSig, standardDialog, func(_, panel ui.Element) {
		panel.Style(
			style.Width(dw), style.Height(dh),
			style.Radius(px(t, radiusSheet)),
			style.Background(k.Bg),
			style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 48, Color: style.RGBA(0, 0, 0, 0.28)}),
		).Label(i18n.T("Settings"))
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			// As wide as the longest name: 诊断与关于, Overlay style.
			ui.Column().Style(style.Width(px(t, settingsColumnW)), style.NoShrink(true), style.Background(k.Sidebar)).Children(func() {
				ui.Row().Style(style.Height(px(t, 52)), style.NoShrink(true), style.Align(style.Center), style.Padding(0, px(t, sp4))).Children(func() {
					ui.Text(i18n.T("Settings")).Style(style.FontSize(px(t, fsSection)), style.FontWeight(600), style.SingleLine(true))
				})
				ui.ScrollView().Key("settings-sections").TrackScroll(a.scrollOf("settings-sections")).Style(style.Grow(1)).Children(func() {
					ui.Column().Style(style.Padding(0, px(t, sp2), px(t, sp2)), style.Gap(px(t, 2))).Children(func() {
						cur := strings.TrimPrefix(ui.Untrack(a.setRouter.Path), "/")
						cur, _, _ = strings.Cut(cur, "/")
						for _, sec := range sections {
							sel := cur == sec.id
							b := ui.ButtonBase().Key("settings-"+sec.id).Style(
								style.Padding(px(t, 6), px(t, sp2)),
								style.Gap(px(t, sp2)),
								style.Radius(px(t, radiusControl)),
								style.Justify(style.Start),
								style.Hover(style.Background(k.Hover)),
							).Label(sec.title).Checked(sel)
							if sel {
								b.Style(style.Background(k.Pressed))
							}
							b.Children(func() {
								col := k.Text2
								if sel {
									col = k.Text
								}
								ui.Icon(sec.icon.Get(sel)).Style(style.Width(px(t, 16)), style.Height(px(t, 16)), style.TextColor(col))
								txt := ui.Text(sec.title).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Grow(1))
								if sel {
									txt.Style(style.FontWeight(600))
								} else {
									txt.Style(style.TextColor(k.G[8]))
								}
								if a.settingsDot(sec.id) {
									statusDot(k.Accent).Tooltip(i18n.T("New reply"))
								}
							})
							b.OnClick(func() {
								a.navigate("/settings/" + sec.id)
							})
						}
					})
				})
			})
			ui.Box().Style(style.Width(1), style.Background(k.Line))
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.setRouter.View(func(r *ui.Route) {
					a.fades.settings.route(r, &a.fades.settingsTab)
					var section settingsSection
					for _, s := range sections {
						if r.Match("/" + s.id) {
							section = s
							break
						}
					}
					ui.Row().Style(style.Height(px(t, 52)), style.NoShrink(true), style.Align(style.Center), style.Padding(0, px(t, sp3), 0, px(t, sp6)), style.Gap(px(t, sp2))).Children(func() {
						ui.Text(section.title).Style(style.FontSize(px(t, fsSection)), style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Grow(1))
						iconButton(icons.Close, i18n.T("Close")).Key("settings-close").OnClick(a.dismissDialog(&a.settingsOpen))
					})
					key := "settings-scroll-" + r.Path()
					ui.ScrollView().Key(key).TrackScroll(a.scrollOf(key)).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
						ui.Column().Style(style.Padding(px(t, sp1), px(t, sp6), px(t, sp6)), style.Gap(px(t, sp4)), style.MaxWidth(px(t, settingsContentMaxW))).Children(func() {
							if section.view == nil {
								ui.Text(i18n.T("There is no page at %s.", a.shownPath())).Style(style.TextColor(style.Palette.TextMuted))
								return
							}
							r.Title(section.title)
							a.lastSettings = section.id
							section.view(a)
						})
					})
				}).Style(style.Grow(1), style.MinHeight(0))
			})
		})
	})
}

// The settings dialog's size: half the window's width plus
// settingsBaseW, half its height plus settingsBaseH (it grows half as
// fast as the window), settingsMaxW × settingsMaxH at most, and at least
// a margin of 5% of the window (6% of its height), sp6 at the least,
// around it: 680×442 in the 800×520 window, 612×387 in the smallest
// (680×440, the margins: as before), 720×560 from 880×756 on. Its column
// of sections is settingsColumnW wide: its longest name in bold (Overlay
// style, 94 DIPs in the tests' font, less on the Mac; 浮窗样式 and 诊断与关于
// are shorter), the icon, gaps and paddings (56) and a little room
// (TestSettingsColumnFits). The content is then 475 wide in the default
// window and 407 in the smallest (it was 495 and 387), settingsContentMaxW
// at most.
const (
	settingsBaseW       = 280
	settingsBaseH       = 182
	settingsMaxW        = 720
	settingsMaxH        = 560
	settingsColumnW     = 156
	settingsContentMaxW = 600
)

func settingsDialogSize(t *ui.Theme, w, h float32) (dw, dh float32) {
	mx := max(px(t, sp6), w*0.05)
	my := max(px(t, sp6), h*0.06)
	dw = min(w-2*mx, w/2+px(t, settingsBaseW), px(t, settingsMaxW))
	dh = min(h-2*my, h/2+px(t, settingsBaseH), px(t, settingsMaxH))
	return dw, dh
}
