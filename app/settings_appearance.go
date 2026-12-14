package main

// Settings → Appearance: the theme, the interface's size and, in the
// Advanced fold, the sidebar's layout (from AudioSmith, with an automatic
// one: icons only while the window is narrow, shell_nav.go) and motion.

import (
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// sidebarRow chooses the sidebar's layout: automatic, names and icons,
// icons only.
func sidebarChoice(ap settings.Appearance) int {
	switch {
	case ap.Rail:
		return 2
	case ap.RailChosen:
		return 1
	}
	return 0
}

// sidebarLabels are the sidebar's layouts, by sidebarChoice.
func sidebarLabels() []string {
	return []string{i18n.T("Automatic"), i18n.T("Names and icons"), i18n.T("Icons only")}
}

func (a *app) sidebarRow() {
	f := &a.settingsForm
	settingRow("sidebar-style", i18n.T("Sidebar"), i18n.T("Automatic: icons only while the window is narrow."), func() {
		sig := bindSig(a, &f.sidebar)
		ui.Segmented(sig, sidebarLabels()...).Key("sidebar-seg").Label(i18n.T("Sidebar")).OnChange(func() {
			f.sidebar = sig.Peek()
			if f.sidebar == 0 {
				a.updateSettings(func(s *settings.Settings) { s.Appearance.Rail, s.Appearance.RailChosen = false, false })
				return
			}
			a.setRail(f.sidebar == 2)
		})
	})
}

func (a *app) appearanceSettings() {
	a.segmentRow("theme", i18n.T("Theme"), "", &a.theme, i18n.T("System"), i18n.T("Light"), i18n.T("Dark")).OnChange(func() {
		theme := settings.Themes[a.theme]
		a.updateSettings(func(s *settings.Settings) { s.Appearance.Theme = theme })
	})
	a.segmentRow("scale", i18n.T("Interface size"), "", &a.scale, scaleLabels...).OnChange(func() {
		scale := settings.Scales[a.scale]
		a.updateSettings(func(s *settings.Settings) { s.Appearance.Scale = scale })
	})
	// Less used: the sidebar's layout, motion.
	f := &a.settingsForm
	sum := summary(i18n.T("%s: %s", i18n.T("Sidebar"), sidebarLabels()[min(max(f.sidebar, 0), 2)]), onOff(i18n.T("Reduce motion"), a.reduceMotion))
	advanced(bindSig(a, &f.appearanceAdvanced), sum, func() {
		a.sidebarRow() // settings_appearance.go
		a.switchRow("motion", i18n.T("Reduce motion"), i18n.T("Also on while the system's Reduce motion is on."),
			&a.reduceMotion, func(s *settings.Settings, on bool) { s.Appearance.ReduceMotion = on })
	}).Key("appearance-advanced")
}
