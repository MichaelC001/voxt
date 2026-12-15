package main

// The window shell (from AudioSmith): the window, the sidebar and the
// router of pages and the overlays every page shares (command palette,
// the shortcut sheet, the settings dialog), and the theme; no status bar:
// notifications are cards at the foot of the sidebar. Its parts live in
// shell_*.go:
//
//	shell_nav.go       the sidebar and the icon rail
//	shell_commands.go  command registry, ⌘K palette, ? sheet, native menu, deep links
//	shell_notices.go   notification cards, the problems they report
//	shell_logs.go      logs page and panel
//	shell_settings.go  settings service wiring, the settings dialog, language, theme
//	pages.go           the pages of the sidebar

import (
	"context"
	"io"
	"log"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/crashlog"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/logs"
	"github.com/hehehai/VoxtMini/internal/notify"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// The main window's size, DIPs: by default and at the least. A size the
// window remembers (StateKey "main") wins over the default, so a window
// left larger by an older version keeps its size.
const (
	windowWidth     = 800
	windowHeight    = 520
	windowMinWidth  = 680
	windowMinHeight = 440
)

const (
	titleBarHeight = 52
	sidebarWidth   = 200
)

// baseFontSize is the platform's text size at 100 %: px scales sizes
// designed for it with the UI scale (settings.Appearance.Scale).
var baseFontSize = ui.LightTheme().FontSize

// curTheme reads the active theme inside helper views whose outer ui.Dynamic
// already tracks c.Theme().
func curTheme(c *ui.Context) *ui.Theme { return ui.Untrack(c.Theme) }

// px scales a size in DIPs designed at 100 % to the theme in use:
// ui.Text(c, s).FontSize(px(t, 12)).
func px(t *ui.Theme, n float32) float32 { return n * t.FontSize / baseFontSize }

// shellState is the shell's view state and the services it owns.
type shellState struct {
	router         *ui.Router
	fades          pageFades
	animateInTests bool // allow tests of motion to advance the window clock
	// nav is the sidebar's choice; navShown the router path it was last
	// synced from (see syncNav).
	nav, navShown string
	lastSettings  string // settings section shown last
	// The settings dialog (0.3): open, and the router of its sections
	// ("/general"), which navigate drives from "/settings/…" paths.
	settingsOpen bool
	setRouter    *ui.Router
	// widthCuts are the page widths the shell's body asked of pageFits.
	widthCuts []float32
	// scrolls keep where the pages' scroll containers are (scrollOf).
	scrolls map[string]*ui.ScrollState

	bus      *core.Bus
	settings settings.Service
	prefs    settings.Settings // the settings, as this thread last saw them
	notes    *notify.Center
	notices  []core.Notification // newest first
	logs     *logs.Ring

	// problemCode: the form of each problem shown (setProblem);
	// problemDismissed: the forms the user dismissed, not shown again
	// this run while they last.
	problemCode, problemDismissed map[string]string

	version string // the app's, beside Settings in the sidebar; "" in tests

	dialogs      map[string]*dialogMotion
	paletteOpen  bool
	paletteQuery string
	paletteSel   int
	sheetOpen    bool
	noticesOpen  bool // the rail's popover of notifications
	logsPanel    bool
	logsSource   string
	logsQuery    string
	logSel       logSelection // the lines selected (shell_logs_select.go)
	logsHeight   float32
	logsDirty    atomic.Bool // a redraw for new lines is on its way
	// logsOnScreen: the last build showed the logs (page or panel) in a
	// shown window; only then do new lines redraw.
	logsOnScreen atomic.Bool
	winAway      bool // the main window hid (windowAway, dock.go)
	resumeFrame  *ui.FrameLoop

	navState          // shell_nav.go
	menuLocale string // locale the native menu was built in
	hasMenu    bool   // the app runs (not a test): it has a menu bar to build
}

func newShellState() shellState {
	return shellState{
		router:       ui.NewRouter("/home"),
		setRouter:    ui.NewRouter("/general"),
		lastSettings: "general",
		logsHeight:   220,
	}
}

// logsRedraw is the shortest time between two redraws for new log lines
// (a model's process may write a line a millisecond).
const logsRedraw = 100 * time.Millisecond

// openShell wires the shell to the library: its bus, the settings it
// keeps in the database, and the notification centre, which keeps info
// and warnings there too (document "notifications").
func (a *app) openShell(lib *library, logDir string) {
	a.bus = lib.bus
	a.router.Transition, a.setRouter.Transition = ui.PageNone, ui.PageNone // shell_motion.go
	a.settings = lib.settings
	a.prefs = lib.settings.Get()
	notes, err := notify.Open(context.Background(), lib.store.Documents(), a.bus)
	if err != nil {
		log.Printf("notifications: %v", err)
	}
	a.notes = notes
	a.notices, _ = notes.List(context.Background())
	a.logDir = logDir // Settings → Storage, Diagnostics
	a.logs = logs.New(logs.Options{Dir: logDir, Bus: a.bus})

	core.On(a.bus, func(ev core.NotificationPosted) {
		a.post(func() { a.noticePosted(ev.Notification) })
	})
	core.On(a.bus, func(ev settings.Changed) {
		a.post(func() { a.settingsChanged(ev.Old, ev.New) })
	})
	core.On(a.bus, func(core.LogAppended) {
		// Lines redraw only the logs that show (else the next build reads
		// them); many may come at once: one redraw for all of them, at
		// most every logsRedraw.
		if !a.logsOnScreen.Load() || !a.logsDirty.CompareAndSwap(false, true) {
			return
		}
		redraw := func() { a.post(func() { a.logsDirty.Store(false) }) }
		if a.win == nil {
			redraw() // tests: at once
			return
		}
		time.AfterFunc(logsRedraw, redraw)
	})
	a.applyLocale()
}

// connectShell routes Go's log lines and deep links to the app before App.Run.
func (a *app) connectShell(crash *crashlog.Run) {
	if a.logDir != "" {
		log.SetOutput(io.MultiWriter(consoleOut(crash), a.logs.Writer("app"))) // crash_report.go
	}
	mygo.App.OnOpenURL(func(u string) { a.post(func() { a.openURL(u) }) })
}

// closeShell waits for the notifications to be saved and flushes the
// logs; it runs on quit.
func (a *app) closeShell() {
	a.notes.Close()
	a.logs.Close()
}

// navigate goes to a router path ("/models"); it does nothing when that
// page shows already (but a Models route's tab or filter, modelsRoute). "/settings/general" opens the settings dialog at
// that section, over the page, and "/settings" at the section shown last;
// any other path closes it.
func (a *app) navigate(path string) {
	a.closeEntry() // history_followup.go: a recording plays, a question runs, only on its entry
	if to, ok := movedPaths[path]; ok {
		path = to
	}
	if to, ok := a.modelsRoute(path); ok { // models_view.go: /remote, /models/speech…
		path = to
	}
	if path == "/settings" || path == "/settings/" {
		path = "/settings/" + a.lastSettings
	}
	if rest, ok := strings.CutPrefix(path, "/settings/"); ok && rest != "" {
		a.lastSettings, _, _ = strings.Cut(rest, "/")
		a.openSettings("/" + rest)
		return
	}
	a.settingsOpen = false
	if path == a.router.Path() {
		a.bump()
		return
	}
	a.router.Push(path)
	a.pageShown(path) // pages.go
	a.bump()
}

// currentPage is the name of the page shown: the first part of its path.
func (a *app) currentPage() string { return section(a.router.Path())[1:] }

// section is the first part of a path: "/settings/models" → "/settings".
func section(path string) string {
	if i := strings.IndexByte(path[1:], '/'); i >= 0 {
		return path[:i+1]
	}
	return path
}

// openWindow opens the main window; it runs in App.WhenReady.
func (a *app) openWindow() {
	a.version = mygo.App.Version()
	a.systemLocale = systemLanguage() // settings_locale.go
	a.hasMenu = true
	a.applyLocale() // also builds the native menu for the first time
	atLogin := mygo.App.WasOpenedAtLogin()
	a.winAway = startHidden(atLogin, a.prefs.General)
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:          "VoxtMini",
		Width:          windowWidth,
		Height:         windowHeight,
		MinWidth:       windowMinWidth,
		MinHeight:      windowMinHeight,
		StateKey:       "main",
		TitleBarStyle:  mygo.TitleBarHiddenInset,
		TitleBarHeight: titleBarHeight,
		Content:        ui.View(a.view),
		Hidden:         a.winAway,
	})
	if !atLogin {
		focusOnLaunch() // dock.go: an agent bundle starts inactive
	}
	a.maybeOnboard()    // onboarding.go: the setup guide, on the first start
	a.syncOpenAtLogin() // shell_settings.go
}

// At login, start as if the user had closed the window. An explicit
// launch always shows it, even when both icons are off.
func startHidden(atLogin bool, g settings.General) bool {
	return atLogin && g.CloseToTray
}

func (a *app) view() {
	c := ui.Current()
	a.uiCtx = c
	a.resumeFrame = ui.OnFrame(func(ui.Frame) bool {
		a.windowBack()
		return a.winAway
	})
	a.syncResumeFrame() // the window may start hidden at login
	a.fades.mount()
	a.shortcuts()
	a.toastsView()  // registered once on the window; renders above dialogs
	a.minuteTicks() // live.go: the history's relative times
	ui.Effect(func() {
		_ = a.rev.Get()
		a.applyTheme(c)
	})
	ui.Effect(func() {
		_ = a.toastRev.Get()
		for _, m := range a.toasts {
			c.Toast(m)
		}
		a.toasts = nil
	})
	// What of the window's size and title bar changes the layout: the
	// window is made anew as that changes, not at every step of a resize
	// (each made it anew: the pages' scroll, hover and focus went), and
	// not before the title bar is known (MyGo 1.0 reads 0 then).
	layout := ui.NewMemo(func() shellLayout { return a.shellLayout(c) })
	// The window in parts, each made anew by what it shows (MyGo 1.0 makes
	// a Dynamic's elements anew: an open menu closes, a field's word being
	// composed goes, a scroll container goes back to its top):
	//   - the frame (the sidebar or the rail beside the page, the split
	//     between them) only as the layout, the rail or the theme change;
	//   - the sidebar, the page and each dialog on a.rev, apart;
	//   - a session's levels and live text, a download's progress, the
	//     history's relative times on liveRev and minuteRev (live.go).
	ui.Effect(func() {
		_ = a.rev.Get()
		_ = a.router.Path()
		a.syncNav()
		a.logsOnScreen.Store(!a.winAway && (a.logsPanel || section(a.router.Path()) == "/logs"))
	})
	type frameKey struct {
		layout shellLayout
		rail   bool
		theme  *ui.Theme
		locale string
	}
	ui.DynamicOn(func() frameKey {
		_ = a.rev.Get()
		return frameKey{layout: layout.Get(), rail: a.railMode(), theme: c.Theme(), locale: i18n.Locale()}
	}, func(frame frameKey) {
		a.building(c, func() {
			t := c.Theme()
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
				a.sidebarFrame(frame.layout, func() { // shell_nav.go: the sidebar or the icon rail
					ui.Dynamic(func() {
						_ = a.rev.Get()
						_ = a.router.Path()
						a.building(c, func() {
							a.pages()
							if a.logsPanel && section(ui.Untrack(a.router.Path)) != "/logs" {
								// At most half the window: the page keeps its header and
								// its first controls (at 680×440 too).
								ph := func() float32 {
									wh := c.Size().Get().Height
									return min(px(t, a.logsHeight), max(px(t, 120), wh/2-px(t, sp6)))
								}
								ui.Divider()
								ui.Column().Key("logs-panel").Style(s.Height(ph), s.NoShrink(true)).Children(func() {
									a.logsView(true)
								})
							}
						})
					})
				})
			})
		})
	})
	ui.Dynamic(func() {
		_ = a.rev.Get()
		_ = c.Theme()
		_ = a.setRouter.Path()
		a.building(c, func() {
			a.settingsDialog()       // shell_settings.go
			a.onboarding()           // onboarding_view.go
			a.shortcutPromptDialog() // settings_shortcuts_family.go
			a.mcpAskDialog()         // mcp_ask.go
			a.palette()
			a.shortcutSheet()
		})
	})
}

// building runs fn as a part of the window is made: a bump meanwhile waits
// (bump), and tests and snapshots, as Reduce motion, show every change at
// once.
func (a *app) building(c *ui.Context, fn func()) {
	was := a.inView
	a.inView = true
	defer func() { a.inView = was }()
	if a.win == nil && !a.animateInTests || a.prefs.Appearance.ReduceMotion {
		c.DisableAnimations()
	}
	fn()
}

// toastsView gives the toasts their place and look: small ink toasts in
// the middle of the page's header (between its title and its actions,
// where it is empty), centred over the page; more stack under it. At the
// window's bottom (MyGo's place) they covered the bars and cards there.
// While the Settings dialog shows, they go to the foot of the dialog
// instead.
func (a *app) toastsView() {
	c := ui.Current()
	size := c.Size()
	ui.ToastViewportBase(
		func(vp ui.Element) {
			vp.PassThrough(true).Style(s.Dynamic(func() s.Attr {
				_ = a.rev.Get()
				t := c.Theme()
				w := size.Get().Width
				page := a.pageWidthOf(c)
				if a.settingsOpen {
					// Over the Settings dialog's foot: its title row is at the top.
					return s.Of(
						s.Align(s.Center),
						s.Gap(px(t, sp2)),
						s.Justify(s.End),
						s.Padding(0, px(t, sp4), px(t, sp6+sp8)),
					)
				}
				return s.Of(
					s.Align(s.Center),
					s.Gap(px(t, sp2)),
					s.Justify(s.Start),
					s.Padding(max(px(t, 4), (titleBarHeight-px(t, 36))/2), px(t, sp4), 0, w-page+px(t, sp4)),
				)
			}))
		},
		func(p ui.ToastParts) {
			t := curTheme(c)
			k := tok(t)
			page := a.pageWidth()
			box := p.Root.Style(
				s.Direction(s.Horizontal),
				s.Align(s.Center),
				s.Gap(px(t, sp3)),
				s.Padding(px(t, 9), px(t, 14)),
				s.Radius(px(t, radiusPopover)),
				s.MaxWidth(min(px(t, 480), page-px(t, sp8))),
				s.Background(k.Ink),
				s.TextColor(k.OnInk),
				s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.22)}),
			)
			box.Children(func() {
				ui.Text(p.Title).Style(s.MinWidth(0), s.Shrink(1))
				if p.Action == "" {
					return
				}
				b := p.ActionButton().Style(
					s.Padding(px(t, 3), px(t, 8)),
					s.Radius(px(t, nestedRadius(radiusPopover, 9-3))), // 6 in: the toast's 9 less its 3
					s.TextColor(k.OnInk),
					s.FontWeight(600),
					s.NoShrink(true),
					s.Hover(s.Background(k.OnInk.Alpha(0.14))),
				).Label(p.Action)
				b.Children(func() { ui.Text(p.Action).Style(s.SingleLine(true)) })
			})
		},
	)
}

// syncNav makes the sidebar follow the router (Back, deep links, ⌘1…),
// but not undo a choice in the sidebar the router has not seen yet.
func (a *app) syncNav() {
	if p := section(a.router.Path()); p != a.navShown {
		a.nav, a.navShown = p, p
	}
}

// showFatal explains, in a dialog, why VoxtMini cannot start (its library
// did not open), then quits. It runs instead of the app.
func showFatal(err error) {
	log.Print(err)
	mygo.App.WhenReady(func() {
		showLanguage(i18n.SetLocale(systemLanguage())) // settings_locale.go
		go func() {
			dataDir, _ := mygo.App.Path(mygo.PathUserData)
			res, _ := mygo.Dialog.Message(mygo.MessageOptions{
				Type:    mygo.MessageError,
				Title:   "VoxtMini",
				Message: i18n.T("VoxtMini cannot open its library"),
				Detail: i18n.T("Your history, dictionary and settings are kept in a database in %s. It could not be opened: %v", dataDir, err) +
					"\n\n" + i18n.T("If a newer VoxtMini created it, use that version. Nothing was changed."),
				Buttons: []string{i18n.T("Quit"), i18n.T("Show the folder")},
			})
			if res.Button == 1 {
				mygo.Shell.OpenPath(dataDir)
			}
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// scrollOf is the scroll state called key, for TrackScroll: the window is
// made anew in a Dynamic over a.rev (MyGo 1.0), and a scroll container
// made anew starts at the top unless it tracks a state kept outside it
// (MyGo 0.10 kept a container's scroll as long as its key showed). Keys
// under "page/" are forgotten as the router goes to another page, so a
// page shown again starts at its top, as it did.
func (a *app) scrollOf(key string) *ui.ScrollState {
	if st, ok := a.scrolls[key]; ok {
		return st
	}
	if a.scrolls == nil {
		a.scrolls = map[string]*ui.ScrollState{}
	}
	st := ui.NewScrollState()
	a.scrolls[key] = st
	return st
}

// forgetScrolls drops the scroll states whose keys start with prefix.
func (a *app) forgetScrolls(prefix string) {
	for k := range a.scrolls {
		if strings.HasPrefix(k, prefix) {
			delete(a.scrolls, k)
		}
	}
}

// shellLayout is what of the window's size and title bar the shell's
// layout depends on (view): whether the window is narrow enough for the
// rail, where the title bar's controls end, and which of the page widths
// asked of pageFits the page reaches.
type shellLayout struct {
	narrow    bool
	titleLeft float32
	fits      string // a '1' or '0' per a.widthCuts
}

func (a *app) shellLayout(c *ui.Context) shellLayout {
	t := c.Theme()
	w := c.Size().Get().Width
	l := shellLayout{narrow: w < px(t, autoRailWidth), titleLeft: c.TitleBar().Get().Left}
	page := a.pageWidthAt(t, w)
	fits := make([]byte, len(a.widthCuts))
	for i, cut := range a.widthCuts {
		fits[i] = '0'
		if page >= cut {
			fits[i] = '1'
		}
	}
	l.fits = string(fits)
	return l
}

// pageFits says whether the page beside the sidebar is at least need wide,
// as the shell's body asks (a side panel inline or as a drawer): the
// window is made anew as the answer changes (shellLayout), not at every
// step of a resize.
func (a *app) pageFits(need float32) bool {
	if !slices.Contains(a.widthCuts, need) {
		a.widthCuts = append(a.widthCuts, need)
	}
	// The frame follows the cut through shellLayout. Sample the current
	// width here too: a new cut isn't in the frame's memo yet.
	return ui.Untrack(a.pageWidth) >= need
}

// onRev makes fn's elements, and makes them anew on a.rev (a part of the
// window: the sidebar, the rail).
func (a *app) onRev(fn func()) {
	c := ui.Current()
	ui.Dynamic(func() {
		_ = a.rev.Get()
		_ = a.router.Path()
		a.syncNav()
		a.building(c, fn)
	})
}
