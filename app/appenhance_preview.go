package main

// App enhancement's preview (appenhance_page.go): which group the app in
// front (or the address) would use, and where a history entry's group came
// from.

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

func (a *app) aePreviewCard(g appctx.Group, m appctx.Match) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	app := m.App
	pv := a.aePrev
	browser := pv.Browser
	fillCard().Style(s.Padding(px(t, sp3), px(t, sp4)), s.Gap(px(t, sp2))).Children(func() {
		ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center)).Children(func() {
			if app.BundleID == "" {
				ui.Icon(icons.WindowFrame.Linear).Style(s.Width(px(t, 16)), s.Height(px(t, 16)), s.TextColor(k.Text2), s.NoShrink(true))
			} else {
				a.appIcon(proto.AppRef{BundleID: app.BundleID}, 20, true)
			}
			name := app.Name
			if name == "" {
				name = app.BundleID
			}
			if name == "" {
				ui.Text(i18n.T("Switch to another app to see which group it falls in.")).Style(s.TextColor(k.Text2), s.Grow(1), s.MinWidth(0))
			} else {
				ui.Text(i18n.T("In front: %s", name)).Style(s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
				if browser {
					tagChip(i18n.T("Browser"))
				}
				ui.Spacer()
			}
			iconButton(icons.Refresh, i18n.T("Read again")).Disabled(app.BundleID == "").OnClick(func() {
				a.refreshPreview(true)
			})
		})
		if app.BundleID == "" {
			return
		}
		ad, okAddr := appctx.ParseAddress(pv.URL)
		if browser {
			addr := ""
			switch {
			case pv.reading:
				addr = i18n.T("Reading the address…")
			case pv.URL != "":
				if okAddr {
					addr = ad.String()
				} else {
					addr = pv.URL
				}
			case !a.helperReady():
				addr = i18n.T("The helper is not running: the address cannot be read.")
			default:
				addr = i18n.T("No address from %s yet: until one shows, it matches only as an app.", app.Name)
			}
			truncText(addr).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text2))
		}
		ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center)).Children(func() {
			if m.Matched() {
				ui.Icon(icons.Target.Linear).Style(s.Width(px(t, 14)), s.Height(px(t, 14)), s.TextColor(k.Accent), s.NoShrink(true))
				ui.Text(i18n.T("Matches %s, %s", m.GroupName(), uitext.SourceText(m.Source, m.Pattern))).Style(s.FontSize(px(t, fsCaption)), s.Grow(1), s.MinWidth(0))
			} else {
				ui.Text(i18n.T("No group matches.")).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text2), s.Grow(1), s.MinWidth(0))
			}
		})
		if g.ID == "" {
			return
		}
		addApp := !g.HasApp(app.BundleID)
		addSite := okAddr && browser && !slices.ContainsFunc(g.URLs, func(u string) bool { return appctx.MatchPattern(u, ad) })
		if !addApp && !addSite {
			return
		}
		ui.Row().Style(s.Gap(px(t, sp1)), s.Align(s.Center), s.Wrap(true), s.Margin(0, 0, 0, -px(t, 4))).Children(func() {
			if addApp {
				quietButton(icons.Add, i18n.T("Add %s to %s", app.Name, g.Name)).Key("ae-pv-add-app").OnClick(func() {
					a.updateGroup(g.ID, func(g *appctx.Group) {
						g.Apps = append(g.Apps, appctx.App{BundleID: app.BundleID, Name: app.Name})
					})
				})
			}
			if addSite {
				host := ad.Host
				quietButton(icons.Add, i18n.T("Add %s to %s", ad.Host, g.Name)).Key("ae-pv-add-site").OnClick(func() {
					a.updateGroup(g.ID, func(g *appctx.Group) { g.URLs = append(g.URLs, host) })
				})
			}
		})
	})
}
