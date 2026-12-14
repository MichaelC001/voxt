package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/agentsetup"
	"github.com/hehehai/VoxtMini/internal/ctlbridge"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/mcp"
)

func (a *app) mcpConnectAgentsCard() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	integrationHeading(i18n.T("Connect agents"), a.loadMCPSetup, nil)

	ctlPath := ctlbridge.CtlPath(a.resourcesDir)
	cmd := agentsetup.DefaultCommand(ctlPath)

	integrationCard().Children(func() {
		for i, cl := range a.mcpClients {
			status := i18n.T("Not detected")
			statusCol := k.Text3
			if cl.Configured {
				status = i18n.T("Configured")
				statusCol = k.Success
			} else if cl.Installed {
				status = i18n.T("Detected")
				statusCol = k.Text2
			}
			integrationRow(i, "integ-mcp-cl-"+cl.ID).Children(func() {
				integrationLabel(cl.Name, status, statusCol)
				addLabel := i18n.T("Add")
				if cl.Configured {
					addLabel = i18n.T("Update")
				}
				ui.Button(addLabel).Key("integ-mcp-add-" + cl.ID).Style(style.NoShrink(true)).OnClick(func() {
					a.openMCPConfigPreview(cl.ID, cl.Name, cmd)
				})
				a.integrationCopy("integ-mcp-copy-"+cl.ID, i18n.T("Copy"), mcpConfigSnippet(cl.ID, cmd))
			})
		}
		a.mcpSkillRow()
	})
}

func (a *app) mcpSkillRow() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	anyInstalled, allCurrent := false, true
	var targets []agentsetup.SkillTarget
	for _, st := range a.mcpSkills {
		if st.Found || st.Installed {
			targets = append(targets, st)
		}
		if st.Installed {
			anyInstalled = true
			if !st.Current {
				allCurrent = false
			}
		} else if st.Found {
			allCurrent = false
		}
	}
	status := i18n.T("Not installed")
	statusCol := k.Text3
	btnLabel := i18n.T("Install")
	if anyInstalled && allCurrent {
		status = i18n.T("Up to date")
		statusCol = k.Success
		btnLabel = i18n.T("Reinstall")
	} else if anyInstalled {
		status = i18n.T("Update available")
		statusCol = k.Warning
		btnLabel = i18n.T("Update")
	}

	integrationRow(len(a.mcpClients), "integ-mcp-skill").Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
			labelTip(ui.Text(i18n.T("VoxtMini skill")).Style(style.FontSize(px(t, fsBody))),
				i18n.T("VoxtMini skill"), px(t, fsBody), 400,
				i18n.T("Installs SKILL.md so agents know how to use VoxtMini's tools cleanly."))
			truncText(status).Style(style.FontSize(px(t, fsMicro)), style.TextColor(statusCol))
		})
		ui.Button(btnLabel).Key("integ-mcp-skill-install").Style(style.NoShrink(true)).OnClick(func() {
			a.installMCPSkills(targets)
		})
	})
}

func (a *app) mcpPreviewDialog() {
	c := ui.Current()
	if !a.mcpPrevOpen {
		return
	}
	t := curTheme(c)
	k := tok(t)
	title := i18n.T("Configure %s", a.mcpPrevTitle)
	prevSig := bindSig(a, &a.mcpPrevOpen)
	a.dialogFrame("integ-mcp-preview", prevSig, title, a.mcpPrev.Path, 500, func() {
		if a.mcpPrevErr != "" {
			ui.Text(a.mcpPrevErr).Style(style.TextColor(k.Danger), style.FontSize(px(t, fsCaption)))
			return
		}
		if !a.mcpPrev.Changes {
			ui.Text(i18n.T("Already up to date.")).Style(style.TextColor(k.Text2))
			return
		}
		ui.Text(i18n.T("A backup will be saved next to the existing file.")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2))
		ui.ScrollView().Key("integ-mcp-diff-scroll").Style(style.MaxHeight(px(t, 220)), style.Padding(px(t, sp2)), style.Radius(px(t, radiusControl)), style.Background(k.Subtle), style.BorderWidth(1), style.BorderColor(k.Line)).
			Children(func() {
				ui.Text(a.mcpPrev.Diff).Style(style.FontSize(px(t, fsMicro))).Selectable()
			})
	}, func() {
		ui.Spacer()
		ui.Button(i18n.T("Cancel")).Key("integ-mcp-prev-cancel").OnClick(func() {
			a.mcpPrevOpen = false
		})
		if a.mcpPrevErr == "" && a.mcpPrev.Changes {
			primaryButton(i18n.T("Apply")).OnClick(func() {
				clientID := a.mcpPrevClient
				cmd := agentsetup.DefaultCommand(ctlbridge.CtlPath(a.resourcesDir))
				a.mcpPrevOpen = false
				a.applyMCPConfig(clientID, cmd)
			})
		}
	})
}

func (a *app) openMCPConfigPreview(clientID, name string, cmd agentsetup.Command) {
	a.mcpPrevClient = clientID
	a.mcpPrevTitle = name
	a.mcpPrevErr = ""
	a.mcpPrev = agentsetup.PreviewResult{}
	a.async(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			a.post(func() {
				a.mcpPrevErr = err.Error()
				a.mcpPrevOpen = true
			})
			return
		}
		prev, err := agentsetup.Preview(home, clientID, cmd)
		a.post(func() {
			a.mcpPrev = prev
			if err != nil {
				a.mcpPrevErr = err.Error()
			}
			a.mcpPrevOpen = true
		})
	})
}

func (a *app) applyMCPConfig(clientID string, cmd agentsetup.Command) {
	a.async(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			a.post(func() { a.toast(err.Error()) })
			return
		}
		_, err = agentsetup.Write(home, clientID, cmd)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.toast(i18n.T("Configuration updated"))
			a.loadMCPSetup()
		})
	})
}

func (a *app) installMCPSkills(targets []agentsetup.SkillTarget) {
	ver := a.version
	a.async(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			a.post(func() { a.toast(err.Error()) })
			return
		}
		dirs := make([]string, 0, len(targets))
		for _, t := range targets {
			dirs = append(dirs, t.Dir)
		}
		if len(dirs) == 0 {
			dirs = []string{filepath.Join(home, ".agents", "skills", agentsetup.ServerName)}
		}
		skill := mcp.Skill(ver)
		for _, dir := range dirs {
			if err := agentsetup.InstallSkill(skill, dir); err != nil {
				a.post(func() { a.toast(err.Error()) })
				return
			}
		}
		a.post(func() {
			a.toast(i18n.T("Skill installed"))
			a.loadMCPSetup()
		})
	})
}

func mcpConfigSnippet(clientID string, cmd agentsetup.Command) string {
	if clientID == agentsetup.Codex {
		return fmt.Sprintf("[mcp_servers.voxtmini]\ncommand = %q\nargs = [%q]\n", cmd.Path, "mcp")
	}
	return fmt.Sprintf("{\n  \"mcpServers\": {\n    \"voxtmini\": {\n      \"command\": %q,\n      \"args\": [\"mcp\"]\n    }\n  }\n}\n", cmd.Path)
}
