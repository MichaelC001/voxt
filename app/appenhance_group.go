package main

// A group's details on the App enhancement page (appenhance_page.go): its
// name and scene prompt, its apps, its addresses and the key pressed after a
// paste.

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// ---- The group ----

// aeSyncFields follows edits from MCP too. Keep spaces as typed while
// the name still agrees with the normalized one in the rules.
func (a *app) aeSyncFields(g appctx.Group) {
	p := &a.aePage
	if p.editFor == g.ID && strings.TrimSpace(p.name) == g.Name && p.prompt == g.Prompt {
		return
	}
	if p.editFor != g.ID {
		p.editFor = g.ID
		p.name = g.Name
		p.urlIn, p.urlErr = "", ""
		p.keyCustom, p.keyErr = false, ""
	} else if strings.TrimSpace(p.name) != g.Name {
		p.name = g.Name
	}
	p.prompt = g.Prompt
	a.syncSignals()
}

func (a *app) aeDetail(g appctx.Group) {
	c := ui.Current()
	t := curTheme(c)
	p := &a.aePage
	a.aeSyncFields(g)
	card().Key("ae-group-card").Children(func() {
		ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center)).Children(func() {
			nameSig := bindSig(a, &p.name)
			ui.TextInput(nameSig).Placeholder(i18n.T("Group name")).OnChange(func() {
				name := nameSig.Peek()
				p.name = name
				a.updateGroup(g.ID, func(g *appctx.Group) { g.Name = name })
			}).Key("ae-name").Label(i18n.T("Group name")).Style(s.Grow(1), s.MinWidth(0))
			onSig := ui.NewSignal(g.Enabled)
			ui.Switch(onSig, "").Key("ae-enabled").Label(i18n.T("Group on")).Tooltip(i18n.T("Group on")).OnChange(func() {
				v := onSig.Peek()
				a.updateGroup(g.ID, func(g *appctx.Group) { g.Enabled = v })
			})
			a.moreMenu("", func(m *ui.Menu) {
				m.Item(i18n.T("Delete the group")).OnClick(func() {
					p.delAsk = true
					a.bump()
				})
			}).Key("ae-more")
		})
		// The features it applies to.
		ui.Row().Style(s.Wrap(true), s.GapX(px(t, sp4)), s.GapY(px(t, sp1)), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(px(t, 6)), s.Align(s.Start)).Children(func() {
				label := i18n.T("Applies to")
				labelTip(caption(label), label, px(t, fsCaption), 400, i18n.T("Translate is off by default: a scene's tone rarely fits a translation."))
			})
			feature := func(key, label string, field func(*appctx.Features) *bool) {
				sig := ui.NewSignal(*field(&g.Features))
				ui.Checkbox(sig, label).Key(key).Label(i18n.T("Use the group for %s", label)).OnChange(func() {
					a.updateGroup(g.ID, func(g *appctx.Group) { *field(&g.Features) = sig.Peek() })
				})
			}
			feature("ae-f-transcribe", i18n.T("Transcribe"), func(f *appctx.Features) *bool { return &f.Transcribe })
			feature("ae-f-translate", i18n.T("Translate"), func(f *appctx.Features) *bool { return &f.Translate })
			feature("ae-f-rewrite", i18n.T("Rewrite"), func(f *appctx.Features) *bool { return &f.Rewrite })
		})
	})
	a.aeScene(g)
	a.aeApps(g)
	a.aeURLs(g)
	a.aeAutoKey(g)
}

// aeScene is the scene prompt.
func (a *app) aeScene(g appctx.Group) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	p := &a.aePage
	sectionTitleTip(i18n.T("Scene prompt"), i18n.T("Added to the features' prompts, never instead of them."))
	promptSig := bindSig(a, &p.prompt)
	ui.TextArea(promptSig).
		Placeholder(i18n.T("For example: this is a team chat; keep it short and casual, no greetings or sign-offs.")).
		OnChange(func() {
			v := promptSig.Peek()
			p.prompt = v
			a.updateGroup(g.ID, func(g *appctx.Group) { g.Prompt = v })
		}).Key("ae-prompt").Label(i18n.T("Scene prompt of the group")).
		Style(s.MinHeight(px(t, 88)))
	ui.Row().Key("ae-vars").Style(s.Wrap(true), s.Gap(px(t, sp1)), s.Align(s.Center)).Children(func() {
		caption(i18n.T("Variables:"))
		for _, name := range compose.VariableNames {
			token := "{{" + name + "}}"
			b := ui.ButtonBase().Key("ae-var-"+name).Style(
				s.Padding(px(t, 2), px(t, 6)),
				s.Radius(px(t, radiusChip)),
				s.Background(k.Hover),
				s.Hover(s.Background(k.Pressed)),
				s.NoShrink(true),
			).Label(token).Tooltip(variableInfo(name))
			b.Children(func() {
				ui.Text(token).Style(s.FontSize(px(t, fsCaption)), s.Font("monospace"), s.SingleLine(true))
			})
			b.OnClick(func() {
				c.WriteClipboard(token)
				a.toast(i18n.T("Copied"))
			})
		}
	})
}

// aeApps are the member apps.
func (a *app) aeApps(g appctx.Group) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	p := &a.aePage
	sectionTitleAdd("ae-add-app", i18n.T("Apps"), i18n.T("A browser here covers the websites no group's rule matches."), i18n.T("Add apps"), func() {
		p.appsOpen, p.appsQuery, p.bundleIn = true, "", ""
		a.loadApps()
		a.bump()
	})
	card().Style(s.Gap(px(t, sp1))).Children(func() {
		if len(g.Apps) == 0 {
			caption(i18n.T("No apps yet."))
		}
		for _, m := range g.Apps {
			ui.Row().Key("ae-app-"+m.BundleID).Style(s.Gap(px(t, sp2)), s.Align(s.Center), s.MinHeight(px(t, 28))).Children(func() {
				a.appIcon(proto.AppRef{BundleID: m.BundleID, Path: a.appPath(m.BundleID)}, 20, true)
				name := m.Name
				if name == "" {
					name = m.BundleID
				}
				ui.Text(name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
				truncText(m.BundleID).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text3), s.Grow(1))
				if appctx.IsBrowser(m.BundleID, a.prefs.AppEnhancement.Browsers) {
					tagChip(i18n.T("Browser"))
				}
				iconButton(icons.Close, i18n.T("Remove %s", name)).OnClick(func() {
					a.updateGroup(g.ID, func(g *appctx.Group) {
						g.Apps = slices.DeleteFunc(g.Apps, func(x appctx.App) bool { return strings.EqualFold(x.BundleID, m.BundleID) })
					})
				})
			})
		}
	})
}

// aeURLs are the website rules.
func (a *app) aeURLs(g appctx.Group) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	p := &a.aePage
	sectionTitleTip(i18n.T("Websites"), i18n.T("A site (github.com), a path (github.com/acme/*) or subdomains (*.notion.so). The most specific rule wins."))
	card().Style(s.Gap(px(t, sp1))).Children(func() {
		if len(g.URLs) == 0 {
			caption(i18n.T("No website rules yet."))
		}
		for i, u := range g.URLs {
			ui.Row().Key(fmt.Sprintf("ae-url-%d", i)).Style(s.Gap(px(t, sp2)), s.Align(s.Center), s.MinHeight(px(t, 28))).Children(func() {
				ui.Icon(icons.LinkMinimalistic2.Linear).Style(s.Width(px(t, 16)), s.Height(px(t, 16)), s.TextColor(k.Text2), s.NoShrink(true))
				ui.Text(u).Style(s.Font("monospace"), s.FontSize(px(t, fsCaption)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
				canon := appctx.CanonicalPattern(u)
				if err := appctx.CheckPattern(u); err != nil {
					iconMark(icons.DangerTriangle, k.Warning, uitext.PatternErrorText(err))
				} else if canon != strings.ToLower(strings.TrimSpace(u)) {
					truncText(i18n.T("matches %s", canon)).Style(s.FontSize(px(t, fsCaption)), s.TextColor(k.Text3))
				}
				ui.Spacer()
				iconButton(icons.Close, i18n.T("Remove %s", u)).OnClick(func() {
					a.updateGroup(g.ID, func(g *appctx.Group) {
						g.URLs = slices.DeleteFunc(g.URLs, func(x string) bool { return x == u })
					})
				})
			})
		}
		ui.Row().Style(s.Gap(px(t, sp2)), s.Align(s.Center)).Children(func() {
			urlSig := bindSig(a, &p.urlIn)
			addURL := func() {
				p.urlIn = urlSig.Peek()
				a.aeAddURL(g)
				a.bump()
			}
			ui.TextInput(urlSig).Placeholder("github.com/acme/*").OnSubmit(addURL).OnChange(func() {
				p.urlIn = urlSig.Peek()
				if p.urlErr != "" {
					p.urlErr = ""
					a.bump()
				}
			}).Key("ae-url-in").Label(i18n.T("New website rule")).
				Style(s.Font("monospace"), s.Grow(1), s.MinWidth(0), s.MaxWidth(px(t, 360)))
			ui.Button(i18n.T("Add")).Key("ae-url-add").Label(i18n.T("Add the website rule")).Disabled(func() bool {
				return strings.TrimSpace(urlSig.Get()) == ""
			}).OnClick(addURL)
		})
		if p.urlErr != "" {
			warnLine(p.urlErr)
		}
	})
}

// aeAddURL adds the typed rule, if it is valid and new.
func (a *app) aeAddURL(g appctx.Group) {
	p := &a.aePage
	u := strings.TrimSpace(p.urlIn)
	if u == "" {
		return
	}
	if err := appctx.CheckPattern(u); err != nil {
		p.urlErr = uitext.PatternErrorText(err)
		return
	}
	canon := appctx.CanonicalPattern(u)
	if slices.ContainsFunc(g.URLs, func(v string) bool { return appctx.CanonicalPattern(v) == canon }) {
		p.urlErr = i18n.T("This rule is in the group already.")
		return
	}
	a.updateGroup(g.ID, func(g *appctx.Group) { g.URLs = append(g.URLs, u) })
	p.urlIn, p.urlErr = "", ""
}

// autoKeys are the auto key choices besides None and Custom.
var autoKeys = []string{"Return", "Command+Return", "Shift+Return", "Control+Return", "Option+Return"}

// aeAutoKey is the key after inserting.
func (a *app) aeAutoKey(g appctx.Group) {
	c := ui.Current()
	t := curTheme(c)
	p := &a.aePage
	sectionTitle(i18n.T("After inserting"))
	settingRow("ae-key", i18n.T("Press a key"), i18n.T("Not pressed when the result shows in the answer card."), func() {
		opts := []string{i18n.T("None")}
		byLabel := map[string]string{i18n.T("None"): ""}
		for _, k := range autoKeys {
			l := uitext.AutoKeyLabel(k)
			opts = append(opts, l)
			byLabel[l] = k
		}
		if cur := appctx.CanonicalAutoKey(g.AutoKey); cur != "" && !slices.Contains(autoKeys, cur) {
			l := uitext.AutoKeyLabel(cur)
			opts = append(opts, l)
			byLabel[l] = cur
		}
		opts = append(opts, i18n.T("Custom"))
		selected := uitext.AutoKeyLabel(g.AutoKey)
		if p.keyCustom {
			selected = i18n.T("Custom")
		}
		selSig := ui.NewSignal(selected)
		ui.Select(selSig, opts).Key("ae-key-sel").Label(i18n.T("Key after inserting")).Style(s.Width(px(t, 180))).OnChange(func() {
			if selSig.Peek() == i18n.T("Custom") {
				p.keyCustom, p.keyText, p.keyErr = true, g.AutoKey, ""
				a.bump()
				return
			}
			keys := byLabel[selSig.Peek()]
			p.keyCustom, p.keyErr = false, ""
			a.updateGroup(g.ID, func(g *appctx.Group) { g.AutoKey = keys })
		})
	})
	if p.keyCustom {
		textSig := bindSig(a, &p.keyText)
		commit := func() {
			p.keyText = textSig.Peek()
			if _, err := appctx.ParseAutoKey(p.keyText); err != nil || strings.TrimSpace(p.keyText) == "" {
				p.keyErr = i18n.T("One key, with modifiers or not: Return, Command+Return, Tab.")
				a.bump()
			} else {
				keys := appctx.CanonicalAutoKey(p.keyText)
				p.keyErr, p.keyCustom = "", false
				a.updateGroup(g.ID, func(g *appctx.Group) { g.AutoKey = keys })
			}
		}
		ui.TextInput(textSig).Placeholder("Command+Return").OnSubmit(commit).OnChange(func() {
			p.keyText = textSig.Peek()
		}).Key("ae-key-custom").Label(i18n.T("Custom key after inserting")).Style(s.Font("monospace"), s.MaxWidth(px(t, 300))).OnFocusLeave(commit)
		if p.keyErr != "" {
			warnLine(p.keyErr)
		} else {
			caption(i18n.T("Type the keys and press Return: Command+Return, Control+Return, Tab."))
		}
	}
}
