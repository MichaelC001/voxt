package main

// In-app confirmation modal for MCP agent approval and action gates
// (Allow once / Allow 1 min / Always allow / Deny).

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/mcp"
	"github.com/hehehai/VoxtMini/internal/settings"
)

type mcpAsk struct {
	q      mcp.Question
	answer chan mcp.Answer
	open   *ui.Signal[bool] // Owned by this prompt, not the app-wide signal cache.
}

type mcpPrompter struct{ a *app }

func (p mcpPrompter) Ask(ctx context.Context, q mcp.Question) mcp.Answer {
	ask := &mcpAsk{q: q, answer: make(chan mcp.Answer, 1)}
	p.a.post(func() {
		p.a.mcpAsks = append(p.a.mcpAsks, ask)
		if p.a.win != nil {
			p.a.win.Show()
			p.a.win.Focus()
		}
	})
	select {
	case ans := <-ask.answer:
		return ans
	case <-ctx.Done():
		p.a.post(func() { p.a.dropMCPAsk(ask) })
		return mcp.Unanswered
	}
}

func (a *app) dropMCPAsk(ask *mcpAsk) {
	a.mcpAsks = slices.DeleteFunc(a.mcpAsks, func(x *mcpAsk) bool { return x == ask })
}

func (a *app) answerMCPAsk(ask *mcpAsk, ans mcp.Answer) {
	cl, kind := ask.q.Client, ask.q.Kind
	if ans == mcp.AllowAlways || (kind == mcp.AskConnect && ans != mcp.Deny && ans != mcp.Unanswered) {
		a.updateSettings(func(s *settings.Settings) {
			if kind == mcp.AskConnect {
				s.MCP.Clients = slices.DeleteFunc(s.MCP.Clients, func(c settings.MCPClient) bool { return c.Key == cl.Key })
			} else {
				found := false
				for i := range s.MCP.Clients {
					if s.MCP.Clients[i].Key == cl.Key {
						setMCPGrant(&s.MCP.Clients[i], kind)
						found = true
					}
				}
				if found {
					return
				}
			}
			client := settings.MCPClient{
				Key:     cl.Key,
				Name:    cl.Name,
				App:     cl.App,
				Path:    cl.Path,
				Team:    cl.Team,
				Allowed: time.Now(),
			}
			setMCPGrant(&client, kind)
			s.MCP.Clients = append(s.MCP.Clients, client)
		})
	}
	a.dropMCPAsk(ask)
	ask.answer <- ans
}

func setMCPGrant(c *settings.MCPClient, kind mcp.AskKind) {
	switch kind {
	case mcp.AskManage:
		c.AlwaysManage = true
	case mcp.AskModel:
		c.AlwaysModels = true
	case mcp.AskTrigger:
		c.AlwaysTrigger = true
	}
}

func (a *app) failMCPAsks() {
	for _, ask := range a.mcpAsks {
		ask.answer <- mcp.Unanswered
	}
	a.mcpAsks = nil
}

func (a *app) mcpAskDialog() {
	c := ui.Current()
	if len(a.mcpAsks) == 0 {
		return
	}
	ask := a.mcpAsks[0]
	t := c.Theme()
	k := tok(t)
	cl := ask.q.Client
	name := mcpAskName(cl)
	if ask.open == nil {
		ask.open = ui.NewSignal(true)
	}
	openSig := ask.open
	ui.Effect(func() {
		if !openSig.Get() && slices.Contains(a.mcpAsks, ask) {
			a.answerMCPAsk(ask, mcp.Deny)
		}
	})

	if ask.q.Kind == mcp.AskConnect {
		a.dialogFrame("mcp-ask", openSig, i18n.T("Allow “%s” to connect?", name), "", 460, func() {
			ui.Text(i18n.T("An AI agent in this program asks to use VoxtMini. Data it reads is sent to its own model provider.")).Style(style.TextColor(k.Text2))
			mcpDetailRow(i18n.T("Program"), cl.Path)
			if cl.Name != "" {
				mcpDetailRow(i18n.T("Agent"), cl.Name)
			}
			team := cl.Team
			if team == "" {
				team = i18n.T("Not signed by a developer team")
			}
			mcpDetailRow(i18n.T("Team ID"), team)
		}, func() {
			ui.Spacer()
			ui.Button(i18n.T("Deny")).Key("mcp-ask-deny").OnClick(func() {
				a.answerMCPAsk(ask, mcp.Deny)
			})
			primaryButton(i18n.T("Always allow")).Key("mcp-ask-allow").OnClick(func() {
				a.answerMCPAsk(ask, mcp.AllowAlways)
			})
		})
		return
	}

	title := mcpActionTitle(ask.q.Kind, name)
	a.dialogFrame("mcp-ask", openSig, title, "", 480, func() {
		if ask.q.Summary != "" {
			ui.Text(ask.q.Summary).Style(style.FontWeight(500))
		}
		if ask.q.Tool != "" {
			mcpDetailRow(i18n.T("Tool"), ask.q.Tool)
		}
		mcpDetailRow(i18n.T("Agent"), cl.Display())
	}, func() {
		ui.Button(i18n.T("Deny")).Key("mcp-ask-deny").OnClick(func() {
			a.answerMCPAsk(ask, mcp.Deny)
		})
		ui.Spacer()
		if !ask.q.EveryTime {
			ui.Button(i18n.T("Allow 1 min")).Key("mcp-ask-min").OnClick(func() {
				a.answerMCPAsk(ask, mcp.AllowMinute)
			})
			ui.Button(i18n.T("Always allow")).Key("mcp-ask-always").OnClick(func() {
				a.answerMCPAsk(ask, mcp.AllowAlways)
			})
		}
		primaryButton(i18n.T("Allow once")).OnClick(func() {
			a.answerMCPAsk(ask, mcp.AllowOnce)
		})
	})
}

func mcpDetailRow(label, value string) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ui.Row().Style(style.Gap(px(t, sp2))).Children(func() {
		ui.Text(label).Style(style.TextColor(k.Text3), style.Width(px(t, 88)), style.NoShrink(true), style.FontSize(px(t, fsCaption)))
		ui.Text(value).Selectable().Style(style.Grow(1), style.MinWidth(0), style.FontSize(px(t, fsCaption)))
	})
}

func mcpActionTitle(kind mcp.AskKind, name string) string {
	switch kind {
	case mcp.AskManage:
		return i18n.T("Allow “%s” to make changes?", name)
	case mcp.AskModel:
		return i18n.T("Allow “%s” to run a model?", name)
	case mcp.AskTrigger:
		return i18n.T("Allow “%s” to trigger a session?", name)
	}
	return i18n.T("Allow “%s”?", name)
}

func mcpAskName(cl mcp.Client) string {
	if cl.App != "" && isInstalledApp(cl.Path) {
		return cl.App
	}
	p := strings.TrimSuffix(cl.Path, "/")
	if p == "" {
		return cl.Display()
	}
	if i := strings.LastIndex(p, "/"); i > 0 {
		if j := strings.LastIndex(p[:i], "/"); j >= 0 {
			return p[j+1:]
		}
	}
	return p
}

func isInstalledApp(path string) bool {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+"/Applications/") {
		return true
	}
	return strings.HasPrefix(path, "/Applications/") || strings.HasPrefix(path, "/System/Applications/")
}
