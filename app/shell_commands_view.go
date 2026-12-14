package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// kbd shows a shortcut as a key cap.
func kbd(keys string) ui.Element {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	return ui.Text(keys).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text2), style.Padding(px(t, 1), px(t, 5)), style.Radius(px(t, radiusChip)), style.Background(k.Subtle), style.BorderWidth(1), style.BorderColor(k.Line), style.SingleLine(true), style.NoShrink(true))
}

// paletteInset is how far the palette's rows sit in: they are rounded
// concentric with it.
const paletteInset = 6

// palette is the ⌘K command palette.
func (a *app) palette() {
	c := ui.Current()
	size := c.Size()
	openSig := bindSig(a, &a.paletteOpen)
	a.dialogOverlay("command-palette", openSig, paletteDialog, func(backdrop, panel ui.Element) {
		querySig := bindSig(a, &a.paletteQuery)
		selSig := bindSig(a, &a.paletteSel)
		selected := ui.NewSelector(selSig)
		// Arrows only repaint the old and new selection. Enter runs the result on screen.
		matches := ui.NewMemoFunc(func() []command {
			a.paletteQuery = querySig.Get()
			return a.paletteItems()
		}, nil)
		t := curTheme(c)
		k := tok(t)
		backdrop.Style(
			style.Justify(style.Start),
			style.Padding(min(px(t, 90), size.Peek().Height*0.12), px(t, sp6), 0),
		)
		panel.Style(
			style.Width(px(t, 560)),
			style.MaxWidth(px(t, 560)),
			style.Radius(px(t, radiusDialog)),
			style.Background(k.Bg),
			style.BorderWidth(1),
			style.BorderColor(k.Line),
			style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Color: style.RGBA(0, 0, 0, 0.22)}),
		).Label(i18n.T("Command palette"))
		ui.Row().Style(style.Padding(px(t, 10), px(t, 14)), style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
			ui.Icon(searchIcon.Linear).Style(style.Width(px(t, 18)), style.Height(px(t, 18)), style.TextColor(k.Text3))
			// A text input rather than ui.SearchField, whose placeholder
			// is not translated; Escape closes the palette.
			search := ui.TextInputBase(querySig).
				Placeholder(i18n.T("Type a command or a page")).
				OnSubmit(func() {
					items := matches.Peek()
					if len(items) > 0 {
						sel := max(0, min(selSig.Peek(), len(items)-1))
						a.runCommand(items[sel])
					}
				})
			search.Key("palette-search").AutoFocus().
				Style(style.Grow(1), style.FontSize(px(t, 15))).
				Label(i18n.T("Search commands")).
				OnChange(func() {
					a.paletteQuery = querySig.Peek()
					a.paletteSel = 0
					selSig.Set(0)
				}).
				OnKey(func(k ui.KeyEvent) bool {
					if k.Mods != 0 || (k.Key != ui.KeyDown && k.Key != ui.KeyUp) {
						return false
					}
					if n := len(matches.Peek()); n > 0 {
						step := 1
						if k.Key == ui.KeyUp {
							step = -1
						}
						a.paletteSel = (selSig.Peek() + step + n) % n
						selSig.Set(a.paletteSel)
					}
					return true
				})
			kbd("Esc")
		})
		ui.Divider()
		ui.ScrollView().Style(style.MaxHeight(func() float32 { return min(px(t, 380), size.Get().Height*0.6) })).Children(func() {
			ui.Dynamic(func() {
				items := matches.Get()
				ui.Column().Style(style.Padding(px(t, paletteInset))).Children(func() {
					if len(items) == 0 {
						ui.Text(i18n.T("No matching commands")).Style(style.TextColor(k.Text2), style.Padding(px(t, 10)))
					}
					group := ""
					for i, cmd := range items {
						if cmd.group != group {
							group = cmd.group
							ui.Text(group).Style(style.FontSize(px(t, fsMicro)), style.FontWeight(600), style.TextColor(k.Text3), style.Padding(px(t, sp2), px(t, 10), px(t, 4)))
						}
						row := ui.ButtonBase().Key("cmd-"+cmd.id).Style(
							style.Padding(px(t, 7), px(t, 10)),
							style.Radius(px(t, nestedRadius(radiusDialog, paletteInset))),
							style.Hover(style.Background(k.Hover)),
						).Label(cmd.title)
						row.Style(style.Dynamic(func() style.Attr {
							if selected.Is(i) {
								return style.Background(k.Pressed)
							}
							return style.Attr{}
						}))
						row.Children(func() {
							ui.Row().Style(style.Grow(1), style.Gap(px(t, 10)), style.Align(style.Center)).Children(func() {
								ui.Icon(cmd.icon).Style(style.Width(px(t, 16)), style.Height(px(t, 16)), style.TextColor(k.Text2))
								ui.Text(cmd.title).Style(style.Grow(1), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
								if cmd.keys != "" {
									kbd(cmd.keys)
								}
							})
						})
						row.OnClick(func() {
							a.runCommand(cmd)
						})
					}
				})
			})
		})
	})
}

// shortcutSheet lists the keyboard shortcuts ("?").
func (a *app) shortcutSheet() {
	c := ui.Current()
	sheetSig := bindSig(a, &a.sheetOpen)
	a.modal("shortcut-sheet", sheetSig, func() {
		t := curTheme(c)
		k := tok(t)
		size := c.Size()
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
			ui.Icon(icons.Keyboard.Linear).Style(style.Width(px(t, 18)), style.Height(px(t, 18)), style.TextColor(k.Text2))
			sectionHeading(i18n.T("Keyboard shortcuts")).Style(style.Grow(1))
		})
		f := a.prefs.Features
		first := func(hs []settings.Hotkey) string {
			if len(hs) == 0 {
				return "—"
			}
			return uitext.HotkeyGlyphs(hs[0].Keys)
		}
		groups := []struct {
			title string
			rows  [][2]string
		}{
			{i18n.T("Anywhere on the Mac"), [][2]string{
				{first(f.Transcribe.Hotkeys), i18n.T("Transcribe")},
				{first(f.Translate.Hotkeys), i18n.T("Translate")},
				{first(f.Rewrite.Hotkeys), i18n.T("Rewrite")},
				{uitext.HotkeyGlyphs(f.PasteLast.Keys), i18n.T("Paste the last result")},
			}},
			{i18n.T("Navigation"), [][2]string{
				{"⌘K", i18n.T("Command palette")},
				{"⌘1  ⌘2", i18n.T("Home, History")},
				{"⌘3 … ⌘6", i18n.T("Transcribe, Translate, Rewrite, App enhancement")},
				{"⌘,", i18n.T("Settings")},
				{"⌘[  ⌘]", i18n.T("Back, forward")},
				{"⇧⌘L", i18n.T("Show or hide the logs panel")},
				{"?", i18n.T("Keyboard shortcuts")},
				{"Esc", i18n.T("Close a dialog or popover")},
			}},
		}
		// The list scrolls in a short window (680×440): Close stays in it.
		ui.ScrollView().Key("sheet-scroll").TrackScroll(a.scrollOf("sheet")).Style(style.MaxHeight(func() float32 { return max(px(t, 160), size.Get().Height-px(t, 180)) })).Children(func() {
			ui.Column().Style(style.Gap(px(t, sp3)), style.Width(px(t, 440)), style.MaxWidth(px(t, 440))).Children(func() {
				for _, g := range groups {
					sectionTitle(g.title)
					ui.Box().Style(style.Columns(style.Tracks(style.Fixed(px(t, 100)), style.Fr(1))), style.GapX(px(t, sp3)), style.GapY(px(t, 6)), style.Align(style.Center)).Children(func() {
						for _, r := range g.rows {
							ui.Row().Children(func() { kbd(r[0]) })
							ui.Text(r[1])
						}
					})
				}
			})
		})
		ui.Row().Style(style.Justify(style.End)).Children(func() {
			ui.Button(i18n.T("Close")).Key("sheet-close").OnClick(func() {
				a.sheetOpen = false
				sheetSig.Set(false)
			})
		})
	})
}
