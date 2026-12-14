package main

// The App enhancement page (/app-enhancement): the
// switch, the groups in a list on the left (a drawer when the window is
// narrow), and the group shown on the right: its name, whether it is on,
// the features it applies to, its scene prompt (layered on top of the
// feature's own clean-up), its apps, its website rules, and the key
// pressed after inserting. A preview at the top says which app is in
// front (the last one before VoxtMini), its address and the group it
// falls in, live. Browsers (built in and the user's) are listed in a
// dialog that says which ones gave an address at the last shortcut.
//
// Every change goes through setRules (appenhance.go): the sessions see it
// at once, the store a moment later.

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// Widths (DIPs at 100 %): the group list, and the least the group's
// column keeps beside it (else the list is a drawer): both fit beside
// the sidebar in the default window (800 wide) and beside the rail in the
// smallest (680).
const (
	aeListW    = 200
	aeMainMinW = 380
)

// aePageState is the page's view state.
type aePageState struct {
	sel  string // the group shown
	list panelState
	// The fields of the group editFor, as typed.
	editFor string
	name    string
	prompt  string
	// The website rule being added, and why it is not valid.
	urlIn  string
	urlErr string
	// The custom key being typed.
	keyCustom bool
	keyText   string
	keyErr    string
	// The Add apps dialog.
	appsOpen    bool
	appsQuery   string
	apps        []proto.AppInfo
	appsLoading bool
	appsErr     string
	bundleIn    string
	// The Browsers dialog.
	browsersOpen bool
	brID, brName string
	// The Delete dialog.
	delAsk bool
}

// aeShown runs when the page shows: the preview reads the app in front.
func (a *app) aeShown() { a.refreshPreview(true) }

// updateGroup changes the group id with fn.
func (a *app) updateGroup(id string, fn func(g *appctx.Group)) {
	r := cloneRules(a.aeRules)
	for i := range r.Groups {
		if r.Groups[i].ID == id {
			fn(&r.Groups[i])
			a.setRules(r)
			return
		}
	}
}

// addGroup adds a group and shows it.
func (a *app) addGroup() {
	r := cloneRules(a.aeRules)
	name := i18n.T("Group %d", len(r.Groups)+1)
	g := appctx.NewGroup(newGroupID(), name)
	r.Groups = append(r.Groups, g)
	a.setRules(r)
	a.aePage.sel = g.ID
	a.aePage.list.open = false // the drawer gives way to the new group
}

// deleteGroup deletes the group shown.
func (a *app) deleteGroup(id string) {
	r := cloneRules(a.aeRules)
	r.Groups = slices.DeleteFunc(r.Groups, func(g appctx.Group) bool { return g.ID == id })
	a.setRules(r)
	a.aePage.sel, a.aePage.editFor = "", ""
	a.toast(i18n.T("Group deleted"))
}

func (a *app) appEnhancementPage() {
	c := ui.Current()
	t := curTheme(c)
	p := &a.aePage
	g, ok := a.aeRules.Group(p.sel)
	if !ok {
		// MCP can delete the selected group while a dialog is open.
		// Never transfer its actions to the next group.
		p.appsOpen, p.delAsk = false, false
		if len(a.aeRules.Groups) > 0 {
			g = a.aeRules.Groups[0]
		}
		p.sel = g.ID
	}
	match := a.previewMatch()
	inline, shown := p.list.layout(a, px(t, aeListW), px(t, aeMainMinW))
	pageHeaderTip(i18n.T("App enhancement"), i18n.T("A group's scene prompt applies while you dictate in its apps or websites."), func() {
		if !inline {
			p.list.toggle(icons.SidebarMinimalistic, shown, i18n.T("Show the groups"), i18n.T("Hide the groups"))
		}
		a.pageHeaderSwitch("ae-on", i18n.T("Use App enhancement"), &a.prefs.AppEnhancement.Enabled,
			func(s *settings.Settings, on bool) { s.AppEnhancement.Enabled = on })
		primaryIconButton(icons.Add, i18n.T("New group")).Key("ae-new-group").OnClick(a.addGroup)
		// The browsers: a setting of the page, not a group, so not in
		// the groups' list.
		iconButton(icons.Global, i18n.T("Browsers")).Key("ae-browsers").
			Tooltip(i18n.T("Browsers: which apps are browsers, read for their tab's address")).OnClick(a.openBrowsers)
	})
	ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
		if shown {
			a.sidePanel("ae-groups", px(t, aeListW), inline, true, i18n.T("Groups"), a.scrollOf("page/ae-groups"), p.list.hide, func() { a.aeGroupList(match.GroupID()) })
		}
		ui.ScrollView().Key("ae-main").TrackScroll(a.scrollOf("page/ae-main")).Style(style.Grow(1), style.MinWidth(0), a.fades.pageTab.show("group/"+g.ID)).Children(func() {
			ui.Column().Style(style.Padding(0, px(t, sp6), px(t, sp6)), style.Gap(px(t, sp3)), style.MaxWidth(px(t, 760))).Children(func() {
				a.aePreviewCard(g, match)
				if !a.prefs.AppEnhancement.Enabled {
					notice("ae-off", noticeInfo, i18n.T("App enhancement is off."), "", nil, nil)
				}
				if a.aeErr != "" {
					notice("ae-err", noticeError, i18n.T("Could not read the groups."), a.aeErr, nil, nil)
				}
				if g.ID == "" {
					a.aeEmpty()
					return
				}
				a.aeDetail(g)
			})
		})
	})
	a.aeAppsDialog(g)
	a.aeBrowsersDialog()
	a.aeDeleteDialog(g)
	a.flushIcons() // appicons.go: the icons the rows asked for
}

// openBrowsers opens the Browsers dialog, with the apps on this Mac.
func (a *app) openBrowsers() {
	p := &a.aePage
	p.browsersOpen = true
	if len(p.apps) == 0 {
		a.loadApps()
	}
	a.bump()
}

// aeEmpty is the page without groups.
func (a *app) aeEmpty() {
	emptyState(appEnhancementIcon, i18n.T("Rules for the app or website in front"),
		i18n.T("Give a group of apps and websites its own scene prompt (chat, mail, code review), added to the features' rules there."), func() {
			ghostIconButton(icons.Add, i18n.T("New group")).OnClick(a.addGroup)
		})
}

// ---- The list ----

// groupSummary is a group's second line: its apps and sites.
func groupSummary(g appctx.Group) string {
	var parts []string
	if n := len(g.Apps); n > 0 {
		parts = append(parts, i18n.N(n, "%d app", "%d apps", n))
	}
	if n := len(g.URLs); n > 0 {
		parts = append(parts, i18n.N(n, "%d website", "%d websites", n))
	}
	if len(parts) == 0 {
		return i18n.T("Empty")
	}
	return strings.Join(parts, " · ")
}

func (a *app) aeGroupList(matchID string) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	p := &a.aePage
	ui.Column().Style(style.Padding(px(t, sp2), px(t, sp2), px(t, sp4)), style.Gap(px(t, 2))).Children(func() {
		for _, g := range a.aeRules.Groups {
			row := ui.ButtonBase().Key("ae-group-"+g.ID).Style(
				style.Padding(px(t, 6), px(t, sp2)),
				style.Radius(px(t, radiusControl)),
				style.Gap(px(t, sp2)),
				style.Align(style.Center),
				style.Hover(style.Background(k.Hover)),
			).Label(g.Name)
			if p.sel == g.ID {
				row.Style(style.Background(k.Pressed))
			}
			row.OnClick(func() {
				p.sel = g.ID
				p.list.open = false
				a.bump()
			})
			row.Children(func() {
				col := k.Success
				if !g.Enabled {
					col = k.G[5]
				}
				statusDot(col)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 1))).Children(func() {
					name := g.Name
					if name == "" {
						name = i18n.T("Untitled")
					}
					tx := ui.Text(name).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
					if !g.Enabled {
						tx.Style(style.TextColor(k.Text2))
					}
					ui.Text(groupSummary(g)).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text3), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				})
				if matchID == g.ID {
					iconMark(icons.Target, k.Accent, i18n.T("Matches the app in front"))
				}
			})
		}
	})
}
