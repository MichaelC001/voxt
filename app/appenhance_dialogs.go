package main

// The App enhancement page's dialogs (appenhance_page.go): adding apps,
// the browsers whose addresses are read, and deleting a group.

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// ---- Dialogs ----

// loadApps asks the helper for the running and installed apps.
func (a *app) loadApps() {
	p := &a.aePage
	if p.appsLoading {
		return
	}
	if !a.helperReady() {
		p.appsErr = i18n.T("The helper is not running: add an app by its bundle ID.")
		return
	}
	p.appsLoading, p.appsErr = true, ""
	helperCall(a, proto.MethodAppList, proto.AppListParams{Installed: true}, 10*time.Second, func(res proto.AppListResult, err error) {
		p.appsLoading = false
		if err != nil {
			p.appsErr = err.Error()
			return
		}
		p.apps = slices.DeleteFunc(res.Apps, func(x proto.AppInfo) bool { return isSelf(proto.App{PID: x.PID, BundleID: x.BundleID}) })
		slices.SortStableFunc(p.apps, func(x, y proto.AppInfo) int {
			switch {
			case x.Running == y.Running:
				return 0
			case x.Running:
				return -1
			}
			return 1
		})
	})
}

func (a *app) aeAppsDialog(g appctx.Group) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	p := &a.aePage
	if !p.appsOpen {
		return
	}
	openSig := bindSig(a, &p.appsOpen)
	querySig := bindSig(a, &p.appsQuery)
	bundleSig := bindSig(a, &p.bundleIn)
	a.dialogFrame("ae-apps-dlg", openSig, i18n.T("Add apps to %s", g.Name), i18n.T("Running apps first, then the ones in Applications."), 480, func() {
		ui.Row().Children(func() { searchField("ae-apps-search", querySig, i18n.T("Search apps"), 0) })
		switch {
		case p.appsLoading:
			ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
				ui.Spinner().Style(style.Width(px(t, 16)), style.Height(px(t, 16)))
				caption(i18n.T("Looking for apps…"))
			})
		case p.appsErr != "":
			warnLine(p.appsErr)
		}
		ui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(querySig.Get()))
			p.appsQuery = querySig.Get()
			shown := 0
			ui.Column().Key("ae-apps-list").Style(style.Gap(px(t, 2))).Children(func() {
				// Icons load as rows show: the first screenful at once, the
				// others as they scroll into view.
				const eager = 12
				for _, app := range p.apps {
					if q != "" && !strings.Contains(strings.ToLower(app.Name), q) && !strings.Contains(strings.ToLower(app.BundleID), q) {
						continue
					}
					shown++
					member := g.HasApp(app.BundleID)
					row := ui.ButtonBase().Key("ae-pick-"+app.BundleID).Style(
						style.Padding(px(t, 6), px(t, sp2)),
						style.Radius(px(t, radiusControl)),
						style.Gap(px(t, sp2)),
						style.Align(style.Center),
						style.Hover(style.Background(k.Hover)),
					).Label(app.Name).Checked(member)
					row.OnClick(func() {
						a.updateGroup(g.ID, func(g *appctx.Group) {
							if g.HasApp(app.BundleID) {
								g.Apps = slices.DeleteFunc(g.Apps, func(m appctx.App) bool { return strings.EqualFold(m.BundleID, app.BundleID) })
							} else {
								g.Apps = append(g.Apps, appctx.App{BundleID: app.BundleID, Name: app.Name})
							}
						})
					})
					inView := row.InView(ui.InViewOptions{})
					eagerRow := shown <= eager
					row.Children(func() {
						if eagerRow {
							a.appIcon(proto.AppRef{BundleID: app.BundleID, Path: app.Path}, 20, true)
						} else {
							ui.Dynamic(func() {
								vis := inView.Get()
								a.appIcon(proto.AppRef{BundleID: app.BundleID, Path: app.Path}, 20, vis)
								if vis {
									a.flushIcons()
								}
							})
						}
						ui.Text(app.Name).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
						truncText(app.BundleID).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text3), style.Grow(1))
						if app.Running {
							tagChip(i18n.T("Running"))
						}
						// In the group: a check at the end (the room kept for
						// the others, so the rows line up).
						mark := ui.Box().Style(style.Width(px(t, 16)), style.Height(px(t, 16)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
						if member {
							mark.Children(func() {
								ui.Icon(icons.CheckCircle.Bold).Style(style.Width(px(t, 16)), style.Height(px(t, 16)), style.TextColor(k.Success))
							})
						}
					})
				}
			})
			if shown == 0 && !p.appsLoading && len(p.apps) > 0 {
				caption(i18n.T("No app matches."))
			}
		})
		ui.Box().Style(style.Height(1), style.Background(k.Line), style.NoShrink(true), style.Margin(px(t, sp1), 0))
		caption(i18n.T("Not listed? Add it by its bundle ID:"))
		addBundle := func() {
			id := strings.TrimSpace(bundleSig.Get())
			if id == "" || strings.ContainsAny(id, " /") {
				return
			}
			a.updateGroup(g.ID, func(g *appctx.Group) {
				if !g.HasApp(id) {
					g.Apps = append(g.Apps, appctx.App{BundleID: id})
				}
			})
			p.bundleIn = ""
			bundleSig.Set("")
		}
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
			a.formInput(&p.bundleIn).Placeholder("com.example.app").OnSubmit(addBundle).Key("ae-bundle-in").Label(i18n.T("Bundle ID")).
				Style(style.Font("monospace"), style.Grow(1), style.MinWidth(0))
			ui.Button(i18n.T("Add")).Key("ae-bundle-add").Label(i18n.T("Add the bundle ID")).Disabled(func() bool {
				id := strings.TrimSpace(bundleSig.Get())
				return id == "" || strings.ContainsAny(id, " /")
			}).OnClick(addBundle)
		})
	}, func() {
		ui.Spacer()
		ui.Button(i18n.T("Done")).Key("ae-apps-done").OnClick(func() {
			p.appsOpen = false
			a.bump()
		})
	})
}

// appPath is the bundle of bundleID as app.list said, "" when it did not
// list it (the helper finds the app by its id).
func (a *app) appPath(bundleID string) string {
	for _, x := range a.aePage.apps {
		if strings.EqualFold(x.BundleID, bundleID) {
			return x.Path
		}
	}
	return ""
}

// browserState says what the last shortcut in a browser told of its
// address.
func (a *app) browserState(b appctx.Browser) (string, noticeKind) {
	if r, ok := a.urlReads[b.BundleID]; ok {
		if r {
			return i18n.T("Address read"), noticeOK
		}
		return i18n.T("No address: app only"), noticeWarn
	}
	if b.Engine == appctx.Gecko || b.Engine == "" {
		return i18n.T("Not tried; may be app only"), noticeInfo
	}
	return i18n.T("Not tried yet"), noticeInfo
}

func (a *app) aeBrowsersDialog() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	p := &a.aePage
	if !p.browsersOpen {
		return
	}
	custom := a.prefs.AppEnhancement.Browsers
	openSig := bindSig(a, &p.browsersOpen)
	brIDSig := bindSig(a, &p.brID)
	brNameSig := bindSig(a, &p.brName)
	a.dialogFrame("ae-browsers-dlg", openSig, i18n.T("Browsers"),
		i18n.T("At each shortcut, VoxtMini reads the tab's address through Accessibility."), 520, func() {
			// The browsers on this Mac (once the helper listed the apps),
			// the others in a line.
			installed := map[string]bool{}
			for _, x := range p.apps {
				installed[strings.ToLower(x.BundleID)] = true
			}
			var shown []appctx.Browser
			var others []string
			for _, b := range appctx.Browsers(custom) {
				if len(p.apps) == 0 || installed[strings.ToLower(b.BundleID)] || !appctx.IsBuiltin(b.BundleID) {
					shown = append(shown, b)
				} else {
					others = append(others, b.Name)
				}
			}
			ui.Column().Key("ae-browser-list").Style(style.Gap(px(t, 2))).Children(func() {
				for _, b := range shown {
					ui.Row().Key("ae-browser-"+b.BundleID).Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.MinHeight(px(t, 30))).Children(func() {
						text, kind := a.browserState(b)
						col := k.Text3
						switch kind {
						case noticeOK:
							col = k.Success
						case noticeWarn:
							col = k.Warning
						}
						a.appIcon(proto.AppRef{BundleID: b.BundleID, Path: a.appPath(b.BundleID)}, 24, true)
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							ui.Text(b.Name).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
							truncText(b.BundleID).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3))
						})
						statusDot(col).Tooltip(text)
						truncText(text).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2), style.MaxWidth(px(t, 200)))
						if !appctx.IsBuiltin(b.BundleID) {
							id := b.BundleID
							iconButton(icons.Close, i18n.T("Remove %s", b.Name)).Key("ae-br-rm-" + b.BundleID).OnClick(func() {
								a.updateSettings(func(s *settings.Settings) {
									s.AppEnhancement.Browsers = slices.DeleteFunc(slices.Clone(s.AppEnhancement.Browsers), func(x settings.Browser) bool {
										return strings.EqualFold(x.BundleID, id)
									})
								})
							})
						}
					})
				}
			})
			if len(others) > 0 {
				caption(i18n.T("Also known when installed: %s.", strings.Join(others, i18n.T(", ")))).Style(style.TextColor(k.Text3))
			}
			ui.Box().Style(style.Height(1), style.Background(k.Line), style.NoShrink(true), style.Margin(px(t, sp1), 0))
			caption(i18n.T("Another browser: its bundle ID (and a name)."))
			ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center), style.Wrap(true)).Children(func() {
				a.formInput(&p.brID).Placeholder("com.example.browser").Key("ae-br-id").Label(i18n.T("Bundle ID")).Style(style.Font("monospace"), style.Grow(1), style.Basis(px(t, 180)), style.MinWidth(0))
				a.formInput(&p.brName).Placeholder(i18n.T("Name")).Key("ae-br-name").Label(i18n.T("Name")).Style(style.Width(px(t, 140)))
				ui.Button(i18n.T("Add")).Key("ae-br-add").Label(i18n.T("Add the browser")).Disabled(func() bool {
					id := strings.TrimSpace(brIDSig.Get())
					return id == "" || strings.ContainsAny(id, " /") || appctx.IsBrowser(id, custom)
				}).OnClick(func() {
					id := strings.TrimSpace(brIDSig.Get())
					if id == "" || strings.ContainsAny(id, " /") || appctx.IsBrowser(id, custom) {
						return
					}
					b := settings.Browser{BundleID: id, Name: strings.TrimSpace(brNameSig.Get())}
					a.updateSettings(func(s *settings.Settings) {
						s.AppEnhancement.Browsers = append(slices.Clone(s.AppEnhancement.Browsers), b)
					})
					p.brID, p.brName = "", ""
					brIDSig.Set("")
					brNameSig.Set("")
				})
			})
		}, func() {
			ui.Spacer()
			ui.Button(i18n.T("Done")).Key("ae-browsers-done").OnClick(func() {
				p.browsersOpen = false
				a.bump()
			})
		})
}

func (a *app) aeDeleteDialog(g appctx.Group) {
	p := &a.aePage
	if !p.delAsk {
		return
	}
	a.dialogFrame("ae-del", bindSig(a, &p.delAsk), i18n.T("Delete “%s”?", g.Name), "", 420, func() {
		ui.Text(i18n.T("Its apps and websites go back to the features' own rules. This cannot be undone."))
	}, func() {
		ui.Spacer()
		ui.Button(i18n.T("Cancel")).Key("ae-del-cancel").AutoFocus().OnClick(func() {
			p.delAsk = false
			a.bump()
		})
		recordButton(i18n.T("Delete")).Key("ae-del-confirm").OnClick(func() {
			p.delAsk = false
			a.deleteGroup(g.ID)
		})
	})
}
