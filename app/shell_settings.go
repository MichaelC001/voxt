package main

// Settings: the settings service seen from the UI (a snapshot in
// a.prefs, kept by settings.Changed), the language and the theme they
// drive, and the settings dialog (⌘,) with its sections under
// /settings/{section}. The dialog is AudioSmith's, with the sections
// every app of the family has and VoxtMini's own: Audio
// (settings_audio.go), Overlay style (settings_overlay.go) and the table
// of Shortcuts (settings_shortcuts.go). The features' own settings live
// on their pages (Transcribe, Translate, Rewrite…).

import (
	"context"
	"reflect"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// settingsState is the settings dialog's sections' view state, embedded
// in app: each section keeps its own struct in its file.
type settingsState struct {
	storageState  // settings_storage.go
	aboutState    // settings_about.go
	feedbackState // feedback_page.go
	settingsForm  // shell_settings.go: the controls that edit a setting
}

// settingsForm is the settings pages' view state: the controls bind to
// these, and their changes go to the service.
type settingsForm struct {
	systemLocale string // mygo.App.Locale(), read when the window opens

	language        string // label
	mainLanguage    string // label
	theme           int
	scale           int
	reduceMotion    bool
	menuBar         bool
	closeToTray     bool
	showInDock      bool
	openAtLogin     bool
	keepResult      bool   // !General.RestoreClipboard
	escCancels      bool   // !Features.EscapeOff (settings_shortcuts.go)
	endCommand      bool   // Features.EndCommand.On
	endChoice       string // the end word's select: a word, or Custom…
	endWord         string // the typed word
	endCustom       bool   // the word is typed, not one of session.EndWords
	keepHistory     bool
	keepAudio       bool
	logText         bool
	mcpEnabled      bool
	mcpRead         bool
	mcpManage       bool
	mcpLocalModels  bool
	mcpRemoteModels bool
	mcpTrigger      bool
	triggerEnabled  bool
	triggerAllowURL bool
	sounds          bool
	skipSilence     bool        // !Audio.VAD.Off
	cleanSound      bool        // !Audio.Clean.Off
	muteOutput      bool        // Audio.MuteOn()
	sidebar         int         // automatic, names and icons, icons only (settings_appearance.go)
	ovStyle         overlayForm // settings_overlay.go
	// The pages' Advanced folds are open (closed at launch, kept while
	// VoxtMini runs).
	audioAdvanced, appearanceAdvanced bool

	clearHistoryAsk bool // Privacy's Clear the history… dialog
	// loginIs is whether macOS opens VoxtMini at login, as last read or
	// set: the setting changes it only when they differ.
	loginIs bool
	// renamed: this start moved the data from the old bundle id's
	// folders (identity.go).
	renamed bool
}

// settingsSection is a section of the settings dialog.
type settingsSection struct {
	id, title, en string
	icon          icons.Icon
	view          func(*app)
}

func settingsSections() []settingsSection {
	return []settingsSection{
		{"general", i18n.T("General"), "General language menu bar Dock login", icons.Settings, (*app).generalSettings},
		{"permissions", i18n.T("Permissions"), "Permissions microphone accessibility privacy", permissionsIcon, (*app).permissionsSettings},
		{"audio", i18n.T("Audio"), "Audio microphone input device sounds silence", icons.MicrophoneLarge, (*app).audioSettings},
		{"overlay", i18n.T("Overlay style"), "Overlay style position opacity corners recording pill", icons.Monitor, (*app).overlaySettings},
		{"shortcuts", i18n.T("Shortcuts"), "Shortcuts hotkeys keys fn", icons.Keyboard, (*app).shortcutsSettings},
		{"appearance", i18n.T("Appearance"), "Appearance theme size sidebar", icons.Pallete2, (*app).appearanceSettings},
		{"privacy", i18n.T("Privacy"), "Privacy history audio logs", icons.ShieldCheck, (*app).privacySettings},
		{"integrations", i18n.T("Integrations"), "Integrations mcp trigger cli url external", icons.Widget2, (*app).integrationsSettings},
		{"storage", i18n.T("Storage"), "Storage disk data folder reset", icons.Database, (*app).storageSettings},
		{"feedback", i18n.T("Feedback"), "Feedback bug report support contact", icons.ChatRoundDots, (*app).feedbackSection},
		// "About" in English: "Diagnostics and about" does not fit the
		// column in bold; Chinese keeps 诊断与关于, which does.
		{"about", i18n.X("settings section", "About"), "Diagnostics about version bug report", icons.InfoCircle, (*app).aboutSettings},
	}
}

// settingsDot: a section has news (Feedback: a reply not read).
func (a *app) settingsDot(id string) bool {
	return id == "feedback" && a.fbUnread() > 0
}

// updateSettings changes the settings: at once in the snapshot, and in
// the service (saved in the background, then announced with Changed).
// fn must only set fields, as it runs on both.
func (a *app) updateSettings(fn func(*settings.Settings)) {
	fn(&a.prefs)
	a.bump()
	st := a.settings
	a.async(func() {
		if err := st.Update(context.Background(), fn); err != nil {
			a.post(func() { a.toast(i18n.T("Could not save the settings: %v", err)) })
		}
	})
}

// settingsChanged applies saved settings to the app.
func (a *app) settingsChanged(old, new settings.Settings) {
	a.prefs = new
	if old.General.MainLanguage != new.General.MainLanguage || old.General.Language != new.General.Language {
		a.savePrompts() // before the built-in texts change language
	}
	a.familySettingsChanged(old, new) // family.go: the shared settings, the manifest
	if old.General.Language != new.General.Language {
		a.applyLocale()
	}
	if old.Appearance.Theme != new.Appearance.Theme && a.fbWin != nil {
		a.fbWin.Invalidate()
	}
	if old.General.MenuBar != new.General.MenuBar {
		a.applyTray() // tray.go
	}
	if old.General.ShowInDock != new.General.ShowInDock {
		a.applyDock() // dock.go
	}
	if old.Updates.BetaOn(a.version) != new.Updates.BetaOn(a.version) {
		a.applyBeta() // updates.go
	}
	if !reflect.DeepEqual(old.AppEnhancement, new.AppEnhancement) {
		a.syncTrees() // appenhance.go
	}
	if !reflect.DeepEqual(old.Features, new.Features) {
		a.syncHotkeys()   // session_hotkeys.go
		a.buildTrayMenu() // the shortcuts it shows
	} else if !slices.Equal(old.Audio.Devices, new.Audio.Devices) {
		a.buildTrayMenu() // tray_mic.go: the microphone checked
	}
	if old.General.LaunchAtLogin != new.General.LaunchAtLogin && new.General.LaunchAtLogin != a.loginIs && a.hasMenu {
		on := new.General.LaunchAtLogin
		go func() {
			err := mygo.App.SetOpenAtLogin(on)
			a.post(func() {
				if err != nil {
					a.toast(i18n.T("Could not change opening at login: %v", err))
					return
				}
				a.loginIs = on
			})
		}()
	}
	if old.Overlay != new.Overlay {
		a.overlayRestyle() // overlay.go
	}
	if old.Models.KeepLoaded != new.Models.KeepLoaded {
		a.applyKeepLoaded(new.Models) // models_keep.go
	}
	if !reflect.DeepEqual(old.Models.Params, new.Models.Params) {
		a.applyModelParams(new.Models) // models_settings.go
	}
	if !reflect.DeepEqual(old.MCP, new.MCP) || !reflect.DeepEqual(old.Trigger, new.Trigger) {
		a.syncIntegrations() // integrations_link.go
	}
	a.historySettingsChanged(old, new) // history_settings_ops.go
	// The problems' cards: the language of their text may have changed
	// (shell_notices.go).
	a.checkModels()
	a.checkHelper()
	if old.General.Language == new.General.Language {
		a.loadSettingsForm() // applyLocale already did so when the language changed
	}
}

// applyTheme sets the frame's theme from the appearance settings: a
// forced light or dark theme, the UI scale, which grows the text and the
// spacing (sizes of our own scale with px), and the design tokens
// (ui_tokens.go) over MyGo's colours.
func (a *app) applyTheme(c *ui.Context) {
	ap := a.prefs.Appearance
	prefScale := c.Preferences().TextScale
	build := func(dark bool) ui.Theme {
		var th ui.Theme
		if dark {
			th = *ui.DarkTheme()
		} else {
			th = *ui.LightTheme()
		}
		if prefScale > 0 {
			th.FontSize *= prefScale
		}
		if s := float32(ap.Scale); s > 0 && s != 1 {
			th.FontSize *= s
			th.Spacing = th.Space(1) * s
		}
		styleTheme(&th)
		return th
	}
	cur := ui.Untrack(c.Theme)
	switch ap.Theme {
	case "light":
		th := build(false)
		if cur == nil || *cur != th {
			c.SetTheme(&th)
		}
	case "dark":
		th := build(true)
		if cur == nil || *cur != th {
			c.SetTheme(&th)
		}
	default:
		light, dark := build(false), build(true)
		want := light
		if cur != nil && cur.Dark {
			want = dark
		}
		if cur == nil || *cur != want {
			c.SetThemes(&light, &dark)
		}
	}
}

var scaleLabels = []string{"90%", "100%", "110%", "125%"}

// loadSettingsForm sets the controls from a.prefs.
func (a *app) loadSettingsForm() {
	s := a.prefs
	f := &a.settingsForm
	f.language = languageOptions()[1+slices.Index(i18n.Supported(), s.General.Language)]
	f.mainLanguage = mainLanguageOptions()[1+slices.Index(mainLanguages, s.General.MainLanguage)]
	f.theme = max(0, slices.Index(settings.Themes, s.Appearance.Theme))
	f.scale = max(0, slices.Index(settings.Scales, s.Appearance.Scale))
	f.reduceMotion = s.Appearance.ReduceMotion
	f.menuBar, f.closeToTray, f.openAtLogin = s.General.MenuBar, s.General.CloseToTray, s.General.LaunchAtLogin
	f.showInDock = s.General.ShowInDock
	f.keepResult = !s.General.RestoreClipboard
	a.loadRecordingForm() // settings_recording.go
	f.keepHistory, f.keepAudio, f.logText = s.Privacy.KeepHistory, s.Privacy.KeepAudio, s.Privacy.LogText
	f.mcpEnabled = s.MCP.Enabled
	f.mcpRead = s.MCP.Enabled
	f.mcpManage = s.MCP.AllowManage
	f.mcpLocalModels = s.MCP.AllowLocalModels
	f.mcpRemoteModels = s.MCP.AllowRemoteModels
	f.mcpTrigger = s.MCP.AllowTrigger
	f.triggerEnabled = s.Trigger.Enabled
	f.triggerAllowURL = s.Trigger.AllowURLOn()
	f.sounds = s.Audio.Sounds
	f.skipSilence = !s.Audio.VAD.Off
	f.cleanSound = !s.Audio.Clean.Off
	f.muteOutput = s.Audio.MuteOn()
	f.sidebar = sidebarChoice(s.Appearance)
	a.loadOverlayForm() // settings_overlay.go
}

// syncOpenAtLogin reads whether macOS opens VoxtMini at login (the user
// may have turned it off in System Settings) and makes the setting say
// so; it runs when the window opens.
func (a *app) syncOpenAtLogin() {
	go func() {
		on := mygo.App.OpenAtLogin()
		a.post(func() {
			if a.reopenAtLogin(on) { // identity.go
				return
			}
			a.loginIs = on
			if on != a.prefs.General.LaunchAtLogin {
				a.updateSettings(func(s *settings.Settings) { s.General.LaunchAtLogin = on })
			}
		})
	}()
}

// openSettings shows the settings dialog at a section's path ("/audio").
func (a *app) openSettings(sub string) {
	if a.setRouter.Path() != sub || !a.settingsOpen {
		a.settingsShown(sub)
	}
	if a.setRouter.Path() != sub {
		a.setRouter.Replace(sub)
	}
	a.settingsOpen = true
	a.bump()
}

// settingsShown runs when the settings dialog goes to a section: sections
// that read something when they show start it here.
func (a *app) settingsShown(sub string) {
	switch sub {
	case "/permissions":
		a.recheckPermissions() // permissions.go
	case "/audio":
		a.loadDevices() // settings_audio.go
	case "/integrations":
		a.loadDevices() // settings_integrations.go
		a.refreshMCPStatus()
		a.loadMCPSetup()
	}
}

// shownPath is the path of what shows: the settings dialog's section
// ("/settings/audio") while it is open, else the page's.
func (a *app) shownPath() string {
	if a.settingsOpen {
		return "/settings" + ui.Untrack(a.setRouter.Path)
	}
	return ui.Untrack(a.router.Path)
}
