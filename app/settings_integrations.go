package main

// Settings → Integrations (/settings/integrations): segmented tabs for
// MCP (settings_integrations_mcp.go) and External trigger (main toggle, URL
// sub-toggle, quick reference for voxtmini-ctl, example URL, and current
// microphones with UID copy buttons).

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/ctlbridge"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

const exampleTriggerURL = "voxtmini://trigger/transcribe?action=toggle&device=<uid>"

func (a *app) integrationsSettings() {
	c := ui.Current()
	t := curTheme(c)
	tabSig := bindSig(a, &a.integTab)
	segmentedFit(tabSig, i18n.T("MCP"), i18n.T("External trigger")).Key("integ-tabs").OnChange(func() {
		a.integTab = tabSig.Peek()
		a.bump()
	})
	ui.Column().Key("integ-body").Style(style.Gap(px(t, sp4)), a.fades.settingsTab.show(itoa(a.integTab))).Children(func() {
		if a.integTab == 0 {
			a.integrationsMCPTab()
		} else {
			a.integrationsTriggerTab()
		}
	})
}

func (a *app) integrationsTriggerTab() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	settingRow("integ-trig-on", i18n.T("Allow external apps to trigger"),
		i18n.T("Let companion apps, Shortcuts or scripts start Transcribe, Translate or Rewrite with a chosen microphone."),
		func() {
			a.settingSwitch(&a.settingsForm.triggerEnabled, func(s *settings.Settings, on bool) { s.Trigger.Enabled = on }).
				Key("integ-trig-on").Label(i18n.T("Allow external apps to trigger"))
		})

	settingRow("integ-trig-url", i18n.T("Allow URL triggers"),
		i18n.T("Accept voxtmini://trigger links from other apps."),
		func() {
			a.settingSwitch(&a.settingsForm.triggerAllowURL, func(s *settings.Settings, on bool) { s.Trigger.AllowURL = &on }).
				Key("integ-trig-url").Label(i18n.T("Allow URL triggers")).Disabled(!a.prefs.Trigger.Enabled)
		})

	sectionTitle(i18n.T("Quick reference"))
	a.copyRefRow("integ-ctl-path", i18n.T("CLI path"), ctlbridge.CtlPath(a.resourcesDir))
	a.copyRefRow("integ-url-example", i18n.T("Example URL"), exampleTriggerURL)

	integrationHeading(i18n.T("Microphones"), a.loadDevices, nil)
	if len(a.audio.devices) == 0 {
		caption(i18n.T("No microphones detected"))
		return
	}
	integrationCard().Children(func() {
		for i, d := range a.audio.devices {
			integrationRow(i, fmt.Sprintf("integ-mic-%d", i)).Children(func() {
				label := d.Name
				if d.Default {
					label += " · " + i18n.T("Default")
				}
				integrationLabel(label, d.ID, k.Text2)
				a.integrationCopy(fmt.Sprintf("integ-mic-copy-%d", i), i18n.T("Copy UID"), d.ID)
			})
		}
	})
}

func integrationHeading(title string, refresh, trailing func()) {
	t := curTheme(ui.Current())
	ui.Row().Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
		sectionTitle(title)
		ui.Spacer()
		iconButton(icons.Refresh, i18n.T("Refresh")).OnClick(refresh)
		if trailing != nil {
			trailing()
		}
	})
}

func integrationCard() ui.Element {
	t := curTheme(ui.Current())
	return card().Style(style.Padding(px(t, sp2), px(t, sp3)), style.Gap(px(t, sp2)))
}

func integrationRow(index int, key string) ui.Element {
	if index > 0 {
		ui.Divider()
	}
	t := curTheme(ui.Current())
	return ui.Row().Key(key).Style(style.Align(style.Center), style.Gap(px(t, sp2)))
}

func integrationLabel(name, status string, color style.Color) {
	t := curTheme(ui.Current())
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
		truncText(name).Style(style.FontSize(px(t, fsBody)))
		truncText(status).Style(style.FontSize(px(t, fsMicro)), style.TextColor(color))
	})
}

func (a *app) integrationCopy(key, label, value string) {
	ui.Button(label).Key(key).Style(style.NoShrink(true)).OnClick(func() {
		ui.Current().WriteClipboard(value)
		a.toast(i18n.T("Copied"))
	})
}

func (a *app) copyRefRow(key, label, value string) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ui.Column().Key(key).Style(style.Gap(px(t, sp1))).Children(func() {
		caption(label)
		ui.Row().Style(style.Align(style.Center), style.Gap(px(t, sp2)), style.Padding(px(t, sp1), px(t, sp2)), style.Radius(px(t, radiusControl)), style.Background(k.Subtle), style.BorderWidth(1), style.BorderColor(k.Line)).Children(func() {
			truncText(value).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text2), style.Grow(1))
			a.integrationCopy(key+"-copy", i18n.T("Copy"), value)
		})
	})
}
