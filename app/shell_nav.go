package main

// The sidebar's layouts (M7a): the full sidebar, resizable, whose width
// and closed sections the settings remember, and the icon rail
// (Settings → Appearance, or the ‹ button) that keeps only the icons;
// until the user chooses, the rail shows while the window is narrow.

import (
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// railWidth is the icon rail's width, DIPs at 100 %.
const railWidth = 52

// navState is the sidebar's view state.
type navState struct {
	navOpen    map[string]*ui.Signal[bool] // sections: open or closed
	sideW      float32                     // the sidebar's width, DIPs at the theme's scale
	sideWScale float32                     // the px factor sideW was computed at
	sideWSave  func()                      // cancels a pending sidebar width save
	// narrowWindow: the window was narrower than autoRailWidth at the
	// last build (railMode).
	narrowWindow bool
}

// autoRailWidth: below this window width (DIPs at 100 %) the automatic
// sidebar shows icons only.
const autoRailWidth = 740

// railMode reports whether the sidebar shows icons only: the user's
// choice (Settings → Appearance, the sidebar's button), else automatic,
// while the window is narrower than autoRailWidth (narrowWindow, set by
// each build). It is the only place that decides.
func (a *app) railMode() bool {
	ap := a.prefs.Appearance
	if ap.Rail || ap.RailChosen {
		return ap.Rail
	}
	return a.narrowWindow
}

// setRail is the user's choice of the sidebar's layout: it stays,
// whatever the window's width.
func (a *app) setRail(on bool) {
	a.updateSettings(func(s *settings.Settings) { s.Appearance.Rail, s.Appearance.RailChosen = on, true })
}

// sectionOpen is the open state of a sidebar section, kept in the
// settings when the user closes it.
func (a *app) sectionOpen(id string) *ui.Signal[bool] {
	if a.navOpen == nil {
		a.navOpen = map[string]*ui.Signal[bool]{}
	}
	p, ok := a.navOpen[id]
	if !ok {
		p = ui.NewSignal(!slices.Contains(a.prefs.Appearance.ClosedSections, id))
		a.navOpen[id] = p
	}
	return p
}

// saveClosedSections saves the sections the user closed or opened.
func (a *app) saveClosedSections() {
	var closed []string
	for _, g := range navGroups {
		if p, ok := a.navOpen[g.id]; ok && !p.Peek() {
			closed = append(closed, g.id)
		}
	}
	if slices.Equal(closed, a.prefs.Appearance.ClosedSections) {
		return
	}
	a.updateSettings(func(s *settings.Settings) { s.Appearance.ClosedSections = closed })
}

// sidebarFrame lays out the sidebar and the page: the rail, or the full
// sidebar beside a divider that resizes it.
func (a *app) sidebarFrame(layout shellLayout, page func()) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	headerInset = 0
	a.narrowWindow = layout.narrow
	if a.railMode() {
		// The window controls (the traffic lights) reach past the rail:
		// page titles move over to keep clear of them.
		headerInset = max(0, layout.titleLeft-px(t, railWidth)-px(t, sp6)+px(t, sp3))
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Width(px(t, railWidth)), style.NoShrink(true), style.Background(k.Sidebar)).Children(func() {
				a.onRev(func() { a.navRail(layout.titleLeft) })
			})
			ui.Box().Style(style.Width(1), style.Background(k.Line))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Background(k.Bg)).Children(page)
		})
		return
	}
	a.noticesOpen = false // the rail's popover
	scale := px(t, 1)
	if a.sideW == 0 || a.sideWScale != scale {
		w := a.prefs.Appearance.SidebarWidth
		if w == 0 {
			w = sidebarWidth
		}
		a.sideW, a.sideWScale = px(t, float32(w)), scale
	}
	lo, hi := px(t, settings.MinSidebarWidth), px(t, settings.MaxSidebarWidth)
	if a.sideW < lo || a.sideW > hi {
		a.sideW = min(max(a.sideW, lo), hi)
	}
	sideWSig := bindSig(a, &a.sideW)
	ui.Split(sideWSig, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(k.Sidebar)).Children(func() { a.onRev(a.sidebar) })
	}, func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Background(k.Bg)).Children(page)
	}).Limits(ui.SplitLimits{FirstMin: lo, FirstMax: hi}).Key("sidebar-split").
		Style(style.Grow(1), style.MinHeight(0)).
		OnChange(func() {
			a.sideW = min(max(sideWSig.Peek(), lo), hi)
			if a.sideWSave != nil {
				a.sideWSave()
			}
			a.sideWSave = c.After(500*time.Millisecond, func() {
				a.sideWSave = nil
				w := float64(a.sideW / scale)
				if w != a.prefs.Appearance.SidebarWidth {
					a.updateSettings(func(s *settings.Settings) { s.Appearance.SidebarWidth = w })
				}
			})
		})
}

// navRail is the sidebar as a column of icons; their titles show as
// tooltips, a badge as a dot.
func (a *app) navRail(titleLeft float32) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	if titleLeft > 0 {
		// The traffic lights sit at the top of the rail: the button goes
		// under them, in a row of its own.
		ui.Box().Style(style.Height(titleBarHeight), style.NoShrink(true)).DragWindow()
		ui.Row().Style(style.NoShrink(true), style.Justify(style.Center)).Children(func() {
			iconButton(icons.SidebarMinimalistic, i18n.T("Show the sidebar")).Key("rail-expand").OnClick(func() {
				a.setRail(false)
			})
		})
	} else {
		ui.Row().Style(style.Height(titleBarHeight), style.NoShrink(true), style.Align(style.End), style.Justify(style.Center), style.Padding(0, 0, px(t, sp1), 0)).DragWindow().Children(func() {
			iconButton(icons.SidebarMinimalistic, i18n.T("Show the sidebar")).Key("rail-expand").OnClick(func() {
				a.setRail(false)
			})
		})
	}
	// Spaced to hold every icon in the smallest window (680×440); a
	// shorter one scrolls the list, with a fade at its foot as the
	// sidebar's.
	ui.Column().Style(style.Align(style.Center), style.Padding(px(t, 2), 0), style.NoShrink(true)).Children(func() {
		a.railButton("rail-search", icons.Magnifer, i18n.T("Command palette"), i18n.T("Command palette")+" (⌘K)", false, "", a.openPalette)
	})
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.ScrollView().Key("rail-scroll").TrackScroll(a.scrollOf("rail")).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Align(style.Center), style.Padding(px(t, 2), 0)).Children(func() {
				for gi, g := range navGroups {
					if gi > 0 {
						ui.Box().Style(style.Height(1), style.Width(px(t, 20)), style.Background(k.Line), style.Margin(px(t, 3), 0))
					}
					for _, p := range g.pages {
						a.railItem(p.path, p.icon, pageTitle(p.path))
					}
				}
			})
		})
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(px(t, 16)), ui.GradientFill(ui.LinearGradient{From: k.Sidebar.Alpha(0), To: k.Sidebar, Angle: 180})).PassThrough(true)
	})
	// Settings, with a dot while there are notifications: then it opens
	// them, with Settings under them (shell_notices.go).
	ui.Column().Style(style.Align(style.Center), style.NoShrink(true), style.Padding(px(t, 4), 0, px(t, 6))).Children(func() {
		tip, dot := i18n.T("Settings")+" (⌘,)", ""
		if n := len(a.notices); n > 0 {
			tip = i18n.N(n, "%d notification", "%d notifications", n) + " · " + tip
			dot = "notices"
		}
		b := a.railButton("rail/settings", icons.Settings, i18n.T("Settings"), tip, a.settingsOpen || a.noticesOpen, dot, func() {
			if len(a.notices) > 0 {
				a.noticesOpen = !a.noticesOpen
				a.bump()
				return
			}
			a.navigate("/settings")
		})
		if len(a.notices) == 0 {
			a.noticesOpen = false
		}
		a.noticePopover(b) // shell_notices.go
	})
}

// railItem is a page's icon in the rail.
func (a *app) railItem(path string, ic icons.Icon, title string) {
	tip := title
	if k := pageKeys(path); k != "" {
		tip += " (" + k + ")"
	}
	selected := !a.settingsOpen && section(ui.Untrack(a.router.Path)) == path
	a.railButton("rail"+path, ic, title, tip, selected, a.navBadge(path), func() { a.navigate(path) })
}

// railButton is a button of the rail: Bold on the pressed face while
// selected, a dot for a badge.
func (a *app) railButton(key string, ic icons.Icon, label, tip string, selected bool, badge string, click func()) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	b := ui.ButtonBase().Key(key).Style(
		style.Width(px(t, 36)), style.Height(px(t, 30)),
		style.Radius(px(t, radiusControl)),
		style.Align(style.Center), style.Justify(style.Center),
		style.Hover(style.Background(k.Hover)),
	).Tooltip(tip).Label(label)
	if selected {
		b.Style(style.Background(k.Pressed))
	}
	b.Children(func() {
		col := k.Text2
		if selected {
			col = k.Text
		}
		ui.Icon(ic.Get(selected)).Style(style.Width(px(t, 18)), style.Height(px(t, 18)), style.TextColor(col))
		if badge != "" {
			col := k.Accent
			if badge == "notices" {
				col = k.Record // notifications: a red dot
			}
			ui.Box().Style(style.Position(style.Absolute), style.Top(px(t, 4)), style.Right(px(t, 5)), style.Width(px(t, 7)), style.Height(px(t, 7)), style.Radius(px(t, radiusPill)), style.Background(col))
		}
	})
	b.OnClick(func() {
		click()
	})
	return b
}

func (a *app) sidebar() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ui.Row().Style(style.Height(titleBarHeight), style.NoShrink(true), style.Align(style.Center), style.Justify(style.End), style.Padding(0, px(t, sp2), 0, 0)).DragWindow().Children(func() {
		iconButton(icons.SidebarMinimalistic, i18n.T("Show icons only")).Key("sidebar-collapse").OnClick(func() {
			a.setRail(true)
		})
	})
	a.sidebarSearch()
	// The sidebar's own theme: icons in the secondary grey, the chosen
	// page's in the text colour (MyGo draws a sidebar item's icon in the
	// accent, and the chosen one's in the accent's text colour).
	side := *t
	side.Accent, side.AccentText = k.Text2, k.Text
	side.SurfaceHover, side.SurfacePressed = k.G[2], k.G[3]
	chosen := side
	chosen.Accent = k.Text
	navSig := bindSig(a, &a.nav)
	// The list scrolls: a fade at its foot says there is more below.
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Sidebar(navSig, func() {
			for _, g := range navGroups {
				items := func() {
					for _, p := range g.pages {
						sel := p.path == a.nav
						th := &side
						if sel {
							th = &chosen
						}
						// ThemeScope: the item's own theme (its icon's
						// colours) without Themed's box, which paints the
						// page's Background around each item.
						ui.ThemeScope(th, func() {
							item := ui.SidebarItem(p.path, p.icon.Get(sel), pageTitle(p.path)).Style(style.Radius(px(t, radiusControl)), style.Padding(px(t, 4), px(t, sp2)))
							if sel {
								// The pressed grey under the pointer and pressed too:
								// MyGo 1.0 paints a chosen item in Accent while the
								// sidebar has the focus (hovered too), and chosen's
								// Accent is the text's colour, for its icon: a pill of
								// the text's colour, the text in it (threads/205).
								item.Style(style.Background(k.Pressed), style.FontWeight(600), style.TextColor(k.Text),
									style.Hover(style.Background(k.Pressed)), style.Pressed(style.Background(k.Pressed)))
							} else {
								item.Style(style.TextColor(k.G[8]))
							}
							if b := a.navBadge(p.path); b != "" {
								item.Children(func() { ui.Badge(b) })
							}
						})
					}
				}
				if g.id == "" {
					items()
					continue
				}
				secOpen := a.sectionOpen(g.id)
				// Padding(0): MyGo 1.0 puts 12 over a section after the first
				// (0.10 put none; the sections kept their 2 apart).
				ui.SidebarSection(groupTitle(g.id), secOpen, items).Key("nav-"+g.id).Style(style.Padding(0), style.Margin(px(t, 2), 0, 0, 0)).OnChange(func() {
					a.saveClosedSections()
				})
			}
		}).Style(style.Grow(1), style.MinHeight(0), style.Background(style.Transparent), style.Padding(0, px(t, 10), px(t, sp2))).Label(i18n.T("Sections")).OnChange(func() {
			a.nav = navSig.Peek()
			a.navigate(a.nav)
		})
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(px(t, 20)), ui.GradientFill(ui.LinearGradient{From: k.Sidebar.Alpha(0), To: k.Sidebar, Angle: 180})).PassThrough(true)
	})
	// The notifications, over Settings (shell_notices.go).
	if len(a.notices) > 0 {
		ui.Column().Style(style.NoShrink(true), style.Padding(px(t, sp1), px(t, 10), px(t, sp2))).Children(func() { a.noticeStack() })
	}
	ui.Column().Style(style.NoShrink(true), style.BorderColor(k.Line), style.BorderWidth(1, 0, 0, 0), style.Padding(px(t, 6), px(t, 10), px(t, 8))).Children(func() {
		b := ghostBase().Key("nav-settings").Style(style.Padding(px(t, 6), px(t, sp2)), style.Gap(px(t, sp2)), style.Justify(style.Start)).Label(i18n.T("Settings")).Tooltip(i18n.T("Settings") + " (⌘,)")
		b.Children(func() {
			ui.Icon(icons.Settings.Get(a.settingsOpen)).Style(style.Width(px(t, 16)), style.Height(px(t, 16)), style.TextColor(k.Text2))
			ui.Text(i18n.T("Settings")).Style(style.TextColor(k.G[8]), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			if a.version != "" {
				ui.Text("v"+a.version).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3), style.SingleLine(true), style.NoShrink(true))
			}
		})
		b.OnClick(func() {
			a.navigate("/settings")
		})
	})
}

// sidebarSearch is the sidebar's search field: it opens the palette.
func (a *app) sidebarSearch() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ui.Column().Style(style.NoShrink(true), style.Padding(0, px(t, 10), px(t, sp2))).Children(func() {
		b := ui.ButtonBase().Key("nav-search").Style(
			style.Padding(px(t, 6), px(t, sp2)),
			style.Gap(px(t, sp2)),
			style.Radius(px(t, radiusControl)),
			style.Background(k.Bg),
			style.BorderWidth(1),
			style.BorderColor(k.Line),
			style.Justify(style.Start),
			style.Hover(style.BorderColor(k.G[4])),
		).Label(i18n.T("Command palette")).Tooltip(i18n.T("Command palette") + " (⌘K)")
		b.Children(func() {
			ui.Icon(icons.Magnifer.Linear).Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.TextColor(k.Text3))
			ui.Text(i18n.T("Search")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text3), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			ui.Text("⌘K").Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3))
		})
		b.OnClick(func() {
			a.openPalette()
		})
	})
}
