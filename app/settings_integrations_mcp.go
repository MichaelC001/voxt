package main

// Settings → Integrations → MCP tab: enable toggle with first-time privacy
// confirmation, live status & self-test, permission scopes, one-click agent
// & skill setup with diff preview, connected agents, and audit records.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
)

func (a *app) integrationsMCPTab() {
	a.mcpMainAndStatus()
	a.mcpPermissionsCard()
	a.mcpConnectAgentsCard()
	a.mcpKnownAgentsCard()
	a.mcpAuditCard()
	a.mcpEnableConfirmDialog()
	a.mcpPreviewDialog()
}

func (a *app) mcpMainAndStatus() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	settingRow("integ-mcp-on", i18n.T("Enable MCP server"),
		i18n.T("Local Unix socket only; no network port is opened."),
		func() {
			sig := bindSig(a, &a.settingsForm.mcpEnabled)
			ui.Switch(sig, "").Key("integ-mcp-on").Label(i18n.T("Enable MCP server")).OnChange(func() {
				on := sig.Peek()
				if on && !a.prefs.MCP.Acknowledged {
					a.settingsForm.mcpEnabled = false
					sig.Set(false)
					a.mcpEnableAsk = true
					a.bump()
					return
				}
				a.settingsForm.mcpEnabled = on
				a.updateSettings(func(s *settings.Settings) { s.MCP.Enabled = on })
			})
		})

	on := a.prefs.MCP.Enabled
	serving := on && a.mcpSrv != nil && a.mcpSrv.Serving()
	statusColor := k.Text3
	statusText := i18n.T("Off")
	if serving {
		statusColor = k.Success
		statusText = i18n.N(
			len(a.mcpLive),
			"Running · local socket · %d agent connected",
			"Running · local socket · %d agents connected",
			len(a.mcpLive),
		)
	} else if on {
		statusColor = k.Warning
		statusText = i18n.T("Starting…")
	}

	ui.Row().Key("integ-mcp-status").Style(style.Align(style.Center), style.Gap(px(t, sp2)), style.Padding(px(t, sp2), px(t, sp3)), style.Radius(px(t, radiusControl)), style.Background(k.Subtle), style.BorderWidth(1), style.BorderColor(k.Line)).
		Children(func() {
			statusDot(statusColor)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
				truncText(statusText).Style(style.FontSize(px(t, fsCaption)))
				if a.mcpTestText != "" {
					col := k.Success
					if a.mcpTestErr {
						col = k.Danger
					}
					truncText(a.mcpTestText).Style(style.FontSize(px(t, fsMicro)), style.TextColor(col))
				}
			})
			btnLabel := i18n.T("Test connection")
			if a.mcpTestBusy {
				btnLabel = i18n.T("Testing…")
			}
			ui.Button(btnLabel).Key("integ-mcp-test").Disabled(!on || a.mcpTestBusy).Style(style.NoShrink(true)).OnClick(a.runMCPSelfTest)
		})
}

func (a *app) mcpPermissionsCard() {
	on := a.prefs.MCP.Enabled

	sectionTitle(i18n.T("Permissions"))
	integrationCard().Children(func() {
		a.mcpPermCheck("integ-mcp-perm-read", &a.settingsForm.mcpRead,
			i18n.T("Read"),
			i18n.T("Read status, history, dictionary, app groups, models and microphones. API keys are never exposed."),
			true, nil)

		a.mcpPermCheck("integ-mcp-perm-manage", &a.settingsForm.mcpManage,
			i18n.T("Manage dictionary, history & rules"),
			i18n.T("Add, edit or delete terms, categories, app groups, or delete individual history entries."),
			!on, func(s *settings.Settings, v bool) { s.MCP.AllowManage = v })

		a.mcpPermCheck("integ-mcp-perm-local", &a.settingsForm.mcpLocalModels,
			i18n.T("Call local models"),
			i18n.T("Invoke installed local speech and language models (including Apple models) for transcription, translation, rewrite or chat."),
			!on, func(s *settings.Settings, v bool) {
				s.MCP.AllowLocalModels = v
				if !v {
					s.MCP.AllowRemoteModels = false
				}
			})

		a.mcpPermCheck("integ-mcp-perm-remote", &a.settingsForm.mcpRemoteModels,
			i18n.T("Allow remote models"),
			i18n.T("Allow agents to call configured remote model services. Audio or text will leave this Mac."),
			!on || !a.prefs.MCP.AllowLocalModels, func(s *settings.Settings, v bool) { s.MCP.AllowRemoteModels = v })

		a.mcpPermCheck("integ-mcp-perm-trigger", &a.settingsForm.mcpTrigger,
			i18n.T("Trigger recording sessions"),
			i18n.T("Start, stop, toggle or cancel a recording session and inspect session state."),
			!on, func(s *settings.Settings, v bool) { s.MCP.AllowTrigger = v })
	})
}

func (a *app) mcpPermCheck(key string, val *bool, label, tip string, disabled bool, set func(*settings.Settings, bool)) {
	c := ui.Current()
	t := curTheme(c)
	ui.Row().Key(key+"-row").Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
		a.settingToggle(ui.Checkbox, val, set).Key(key).Label(label).Disabled(disabled)
		labelTip(ui.Text(label).Style(style.FontSize(px(t, fsBody))), label, px(t, fsBody), 400, tip)
	})
}

func (a *app) mcpEnableConfirmDialog() {
	c := ui.Current()
	if !a.mcpEnableAsk {
		return
	}
	k := tok(curTheme(c))
	askSig := bindSig(a, &a.mcpEnableAsk)
	a.dialogFrame("integ-mcp-confirm", askSig, i18n.T("Enable MCP server?"), "", 440, func() {
		ui.Text(i18n.T("Data read by connected AI agents is sent to their own model providers. VoxtMini only listens on a local Unix socket and never opens a network port.")).Style(style.TextColor(k.Text2))
	}, func() {
		ui.Spacer()
		ui.Button(i18n.T("Cancel")).Key("integ-mcp-confirm-cancel").OnClick(a.dismissDialog(&a.mcpEnableAsk))
		primaryButton(i18n.T("Enable")).Key("integ-mcp-confirm-enable").OnClick(func() {
			a.mcpEnableAsk = false
			askSig.Set(false)
			a.updateSettings(func(s *settings.Settings) {
				s.MCP.Acknowledged = true
				s.MCP.Enabled = true
			})
		})
	})
}
