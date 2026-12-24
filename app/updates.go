package main

// Updates: MyGo's updater plugin in native UI (native.Plugin, main.go)
// checks actnow.dev once a day. What a daily check finds shows quietly, as
// a card at the foot of the sidebar ("Update available", Install), not as
// a window popping up over the app the user dictates into
// (updater.Options.Found, updateFound); Install, or Check for Updates, opens the plugin's
// window with the version's notes, in the language VoxtMini shows, which
// installs it (a delta when there is one) on the user's word, then offers
// to restart. Its
// "Check for Updates" is ours, in the app menu, the menu bar icon's menu,
// the palette and Settings → About, which also shows its two preferences.
// Release builds only: `updates` is put in mygo.json by the release
// workflow (docs/release.md), so other builds cannot update themselves.
//
// An installed update is staged: on macOS MyGo replaces VoxtMini.app once
// the running version has exited (the window's Relaunch, a quit, a
// crash), so that the Dock keeps its tile. From the install on
// (updater.OnInstalled), the app behaves as an updated one, as when the
// updater replaced the bundle at once (MyGo 0.5): the supervisor starts no
// helper (helper.FailUpdated) and a card asks to restart VoxtMini
// (appUpdated). Besides the staged update (updateStaged), a timer, a check
// and the helper's failure look for a bundle replaced on disk by other
// means, such as a new copy dragged over the running one (checkBundle,
// appbundle.Updated).
//
// Beta updates (Settings → About): betas are in the feed's beta channel
// (https://actnow.dev/updates/voxtmini/beta, whose manifest is the newer
// of the newest beta and release), which MyGo reads only while
// mygo.Updater.SetPrereleases is on (mygo.json updates.prereleases);
// the switch is Updates.Beta in VoxtMini's settings, on by default while
// the running version is itself a beta (settings.Updates.BetaOn), and
// applied when the app starts and when it changes (applyBeta).

import (
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// updateCheck is the update check of -tags updatecheck builds
// (update_check.go, scripts/mac-update-e2e.sh); nil in others.
var updateCheck func(report string)

// argAfter is the argument after flag on the command line ("": none).
func argAfter(flag string) string {
	for i := 1; i+1 < len(os.Args); i++ {
		if os.Args[i] == flag {
			return os.Args[i+1]
		}
	}
	return ""
}

// updateService is what VoxtMini uses of the updater plugin, a fake in
// tests (the plugin's functions panic without it).
type updateService interface {
	// Prefs reads the preferences (updater.json) and whether this build
	// can update itself: I/O, on a goroutine.
	Prefs() updatePrefs
	SetAutomaticChecks(on bool)
	SetAutomaticDownloads(on bool)
	// SetPrereleases makes checks offer betas too (memory only).
	SetPrereleases(on bool)
	// CheckNow checks as the user asked: the update window shows at once.
	CheckNow()
	// OnChange calls fn on the main thread after the preferences or the
	// time of the last check changed.
	OnChange(fn func()) (off func())
	// OnInstalled calls fn on the main thread once an update is installed
	// (staged: it replaces the app as VoxtMini exits).
	OnInstalled(fn func()) (off func())
}

// updatePrefs is a snapshot of the updater for Settings → About.
type updatePrefs struct {
	Enabled     bool // this build can update itself
	AutoCheck   bool // checks once a day in the background
	AutoInstall bool // installs what a background check finds without asking
	LastCheck   time.Time
}

// pluginUpdates is the updater plugin (mygo.Use(native.New(...))).
type pluginUpdates struct{}

func (pluginUpdates) Prefs() updatePrefs {
	return updatePrefs{
		Enabled: mygo.Updater.Enabled(), AutoCheck: updater.AutomaticChecks(),
		AutoInstall: updater.AutomaticDownloads(), LastCheck: updater.LastCheck(),
	}
}
func (pluginUpdates) SetAutomaticChecks(on bool)      { updater.SetAutomaticChecks(on) }
func (pluginUpdates) SetAutomaticDownloads(on bool)   { updater.SetAutomaticDownloads(on) }
func (pluginUpdates) SetPrereleases(on bool)          { mygo.Updater.SetPrereleases(on) }
func (pluginUpdates) CheckNow()                       { updater.CheckForUpdates() }
func (pluginUpdates) OnChange(fn func()) (off func()) { return updater.OnChange(fn) }
func (pluginUpdates) OnInstalled(fn func()) (off func()) {
	return updater.OnInstalled(fn)
}

// updateStaged is set once an update was installed, which replaces the app
// on disk when VoxtMini exits: from then on the app is stale (appStale) as
// one whose bundle was replaced. Any goroutine.
var updateStaged atomic.Bool

// updateState is the updater as the UI sees it.
type updateState struct {
	upd        updateService // nil: no updater (the overlay check)
	updPrefs   updatePrefs   // as Prefs last said
	updKnown   bool          // updPrefs was read
	updLoading bool
	// bundleStale reports that the app on disk is another version than
	// the one running (appbundle.Updated); nil: never (tests set it).
	bundleStale func() bool
	// bundleUpdated is set once it did: the card asks to restart.
	bundleUpdated bool
	// updateVersion is a version a daily check found, until Install or an
	// installed update: the menus offer it (updateMenuItems).
	updateVersion string
}

// The update's card: its ID, and the links of its actions (cardAction),
// which open the update window (a version found) or restart VoxtMini (an
// update installed).
const (
	problemUpdate     = "problem/update"
	linkInstallUpdate = "action:install-update"
	linkRelaunch      = "action:relaunch"
)

// bundleWatch is how often the running app looks for an update installed
// in the background.
const bundleWatch = time.Minute

// connectUpdates follows the updater's preferences; main calls it with
// upd and bundleStale set.
func (a *app) connectUpdates() {
	// A card kept from before a restart: the restart finished the update.
	a.setProblem(problemUpdate, "", nil)
	if a.upd == nil {
		return
	}
	a.upd.OnChange(func() {
		a.post(func() {
			a.updKnown = false
			a.loadUpdates()
			a.checkBundle() // a check may be followed by an install
		})
	})
	a.upd.OnInstalled(func() {
		updateStaged.Store(true)
		a.post(a.checkBundle) // stale now: the card, no helper
	})
}

// loadUpdates reads the updater's preferences in the background.
func (a *app) loadUpdates() {
	if a.upd == nil || a.updLoading || a.updKnown {
		return
	}
	a.updLoading = true
	upd := a.upd
	a.async(func() {
		p := upd.Prefs()
		a.post(func() { a.updPrefs, a.updKnown, a.updLoading = p, true, false })
	})
}

// checkForUpdates opens the update window (the menus, the palette,
// Settings → About).
func (a *app) checkForUpdates() {
	if a.upd != nil {
		a.step("check_updates")
		a.upd.CheckNow()
	}
}

// updateFound hears of a version a daily check found (the plugin's
// goroutine; updater.Options.Found): the card shows it, the window does
// not pop up.
func (a *app) updateFound(version string) bool {
	a.post(func() { a.updateAvailable(version) })
	return true
}

// updateAvailable shows the card of a version found, unless an update is
// installed already (its own card asks to restart).
func (a *app) updateAvailable(version string) {
	if a.bundleUpdated {
		return
	}
	a.updateVersion = version
	a.buildTrayMenu() // tray.go: Update to …
	a.setProblem(problemUpdate, "available "+version, &core.Notification{Severity: core.SeverityInfo,
		Title: i18n.T("Update available"), Body: i18n.T("Version %s", version), Link: linkInstallUpdate})
}

// installUpdate is the card's Install: the card goes, the update window
// opens with the version's notes and installs it on the user's word.
func (a *app) installUpdate() {
	a.setProblem(problemUpdate, "", nil)
	a.updateVersion = ""
	a.buildTrayMenu()
	a.checkForUpdates()
}

// updateMenuItems is Check for Updates for a menu, after Update to x when
// a daily check found a version (none without the updater); act runs a
// function on the main thread.
func (a *app) updateMenuItems(act func(func()) func(*mygo.MenuItem, *mygo.Window)) []*mygo.MenuItem {
	if a.upd == nil {
		return nil
	}
	var items []*mygo.MenuItem
	if a.updateVersion != "" {
		items = append(items, &mygo.MenuItem{Label: i18n.T("Update to %s", a.updateVersion), Click: act(a.installUpdate)})
	}
	return append(items, &mygo.MenuItem{Label: i18n.T("Check for Updates"), Click: act(a.checkForUpdates)})
}

// setAutoCheck and setAutoInstall change the updater's preferences
// (Settings → About), which it saves.
func (a *app) setAutoCheck(on bool) {
	a.updPrefs.AutoCheck = on
	upd := a.upd
	a.async(func() { upd.SetAutomaticChecks(on) })
}

// betaOn reports whether updates include betas: the user's choice, else
// whether this version is a beta.
func (a *app) betaOn() bool { return a.prefs.Updates.BetaOn(a.version) }

// applyBeta tells the updater whether to offer betas; it runs once the
// version is known (main, after openWindow) and when the choice changes.
func (a *app) applyBeta() {
	if a.upd != nil {
		a.upd.SetPrereleases(a.betaOn())
	}
}

// setBeta is the user's choice of Beta updates, which lasts.
func (a *app) setBeta(on bool) {
	a.updateSettings(func(s *settings.Settings) { s.Updates.Beta = &on })
	a.applyBeta()
}

func (a *app) setAutoInstall(on bool) {
	a.updPrefs.AutoInstall = on
	upd := a.upd
	a.async(func() { upd.SetAutomaticDownloads(on) })
}

// watchBundle looks for an update installed while VoxtMini runs, every
// bundleWatch; it runs once the window is open.
func (a *app) watchBundle() {
	if a.bundleStale == nil {
		return
	}
	stale := a.bundleStale
	go func() {
		t := time.NewTicker(bundleWatch)
		defer t.Stop()
		for range t.C {
			if stale() {
				a.post(a.appUpdated)
				return
			}
		}
	}()
}

// checkBundle looks for an installed update once, in the background.
func (a *app) checkBundle() {
	if a.bundleStale == nil || a.bundleUpdated {
		return
	}
	stale := a.bundleStale
	a.async(func() {
		if stale() {
			a.post(a.appUpdated)
		}
	})
}

// appUpdated shows that an update is installed and VoxtMini is to
// restart: a card (with Restart VoxtMini), Settings → About and Home.
func (a *app) appUpdated() {
	a.bundleUpdated = true
	a.updateVersion = ""
	a.buildTrayMenu()
	a.setProblem(problemUpdate, "installed", &core.Notification{Severity: core.SeverityWarning,
		Title: i18n.T("Update installed"), Body: i18n.T("Restart VoxtMini to finish updating."), Link: linkRelaunch})
}

// relaunch restarts VoxtMini into the version on disk: the quit stops the
// helper (OnQuit), the new version starts its own.
func (a *app) relaunch() { appRelaunch() }

// updateSettingsSection is the Updates part of Settings → About.
func (a *app) updateSettingsSection() {
	if a.upd == nil {
		return
	}
	a.loadUpdates()
	p := a.updPrefs
	sectionTitle(i18n.T("Updates"))
	if a.bundleUpdated {
		settingRowNote("about-relaunch", i18n.T("Update installed"), i18n.T("The new version runs once VoxtMini restarts."), func() {
			primaryButton(i18n.T("Restart VoxtMini")).OnClick(func() {
				a.relaunch()
			})
		})
	}
	var desc, tip string
	switch {
	case !a.updKnown:
	case !p.Enabled:
		desc = i18n.T("This copy cannot update itself. Move VoxtMini to Applications.")
		tip = i18n.T("It is a development build, or it is in a folder VoxtMini cannot write to.")
	case p.LastCheck.IsZero():
		desc = i18n.T("Not checked yet.")
	default:
		desc = i18n.T("Last checked %s.", uitext.TimeAgo(p.LastCheck))
	}
	settingRowNoteTip("about-update", i18n.T("Check for updates"), tip, desc, func() {
		uiButton(i18n.T("Check for Updates")).Key("about-update").OnClick(func() {
			a.checkForUpdates()
		})
	})
	if !a.updKnown || !p.Enabled {
		return
	}
	settingRow("about-update-auto", i18n.T("Check automatically"), i18n.T("Once a day. A new version installs only when you say so."), func() {
		sig := bindSig(a, &a.updPrefs.AutoCheck)
		ui.Switch(sig, "").Key("about-update-auto-switch").Label(i18n.T("Check for updates automatically")).OnChange(func() {
			a.updPrefs.AutoCheck = sig.Peek()
			a.setAutoCheck(a.updPrefs.AutoCheck)
			a.bump()
		})
	})
	beta := a.betaOn()
	note := i18n.T("Betas bring new features sooner, and more bugs.")
	if !beta && strings.Contains(a.version, "-") {
		note = i18n.T("This beta stays until a newer release comes out.")
	}
	settingRow("about-update-beta", i18n.T("Beta updates"), note, func() {
		sig := ui.NewSignal(beta)
		ui.Switch(sig, "").Key("about-update-beta-switch").Label(i18n.T("Get beta versions")).OnChange(func() {
			a.setBeta(sig.Peek())
			a.bump()
		})
	})
	settingRow("about-update-install", i18n.T("Install updates automatically"), i18n.T("VoxtMini then asks to restart."), func() {
		sig := bindSig(a, &a.updPrefs.AutoInstall)
		ui.Switch(sig, "").Key("about-update-install-switch").Label(i18n.T("Install updates without asking")).Disabled(!a.updPrefs.AutoCheck).OnChange(func() {
			a.updPrefs.AutoInstall = sig.Peek()
			a.setAutoInstall(a.updPrefs.AutoInstall)
			a.bump()
		})
	})
}
