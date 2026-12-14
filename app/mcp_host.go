package main

// mcpHost implements internal/mcp.Host against VoxtMini's real store,
// app enhancement groups, models, microphones, and external trigger service.

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/hehehai/VoxtMini/internal/ctlbridge"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/mcp"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/trigger"
)

type mcpHost struct{ a *app }

var _ mcp.Host = mcpHost{}

func (h mcpHost) Policy() mcp.Policy {
	if h.a.settings == nil {
		return mcp.Policy{}
	}
	s := h.a.settings.Get().MCP
	clients := make(map[string]mcp.ClientGrant, len(s.Clients))
	for _, c := range s.Clients {
		clients[c.Key] = mcp.ClientGrant{
			Allowed:       true,
			AlwaysManage:  c.AlwaysManage,
			AlwaysModels:  c.AlwaysModels,
			AlwaysTrigger: c.AlwaysTrigger,
		}
	}
	return mcp.Policy{
		Enabled:           s.Enabled,
		AllowManage:       s.AllowManage,
		AllowLocalModels:  s.AllowLocalModels,
		AllowRemoteModels: s.AllowLocalModels && s.AllowRemoteModels,
		AllowTrigger:      s.AllowTrigger,
		Clients:           clients,
	}
}

func (h mcpHost) Ready() error {
	if h.a.lib == nil || h.a.lib.store == nil {
		return errors.New("VoxtMini store is not ready")
	}
	return nil
}

func (h mcpHost) Changed() {
	h.a.post(h.a.refreshMCPStatus)
}

func (h mcpHost) Overview(ctx context.Context) (mcp.Overview, error) {
	st, _ := h.SessionStatus(ctx)
	mics, _ := h.ListMicrophones(ctx)
	models, _ := h.ListModels(ctx, "")
	ms := make([]mcp.ModelSummary, 0, len(models))
	for _, m := range models {
		ms = append(ms, mcp.ModelSummary{
			ID:     m.ID,
			Name:   m.Name,
			Kind:   m.Kind,
			Source: m.Source,
			Ready:  m.Ready,
		})
	}
	var counts mcp.OverviewCounts
	if h.a.lib != nil && h.a.lib.store != nil {
		// Count rows in SQLite; never read full transcripts or terms just to count them.
		if stats, err := h.a.lib.store.Stats(ctx); err == nil {
			counts.History = stats.History
			counts.Terms = stats.Dictionary
		}
		if cats, err := h.a.lib.store.Dictionary().Categories(ctx); err == nil {
			counts.Categories = len(cats)
		}
	}
	if h.a.aeBook != nil {
		counts.AppGroups = len(h.a.aeBook.get().Groups)
	}
	return mcp.Overview{
		AppVersion: h.a.version,
		Session:    st,
		// The server fills Permissions from the policy that authorized the call.
		Counts:      counts,
		Models:      ms,
		Microphones: mics,
	}, nil
}

func (h mcpHost) ListModels(_ context.Context, kind string) ([]mcp.ModelInfo, error) {
	if h.a.local == nil {
		return nil, nil
	}
	var out []mcp.ModelInfo
	add := func(lk local.Kind, label string) {
		for i, m := range h.a.local.Installed(lk) {
			src := modelSource(m)
			out = append(out, mcp.ModelInfo{
				ID:        m.ID,
				Name:      m.Name,
				Kind:      label,
				Source:    src,
				Installed: true,
				Ready:     true,
				Features:  append([]string(nil), m.Features...),
				Default:   i == 0 && !m.Remote,
			})
		}
	}
	if kind == "" || kind == "speech" {
		add(local.ASR, "speech")
	}
	if kind == "" || kind == "language" {
		add(local.LLM, "language")
	}
	return out, nil
}

func (h mcpHost) ListMicrophones(ctx context.Context) ([]mcp.Microphone, error) {
	devs, err := h.a.triggerDevices(ctx)
	if err != nil {
		return nil, err
	}
	prefs := h.a.settings.Get().Audio.Devices
	prio := make(map[string]int, len(prefs))
	for i, id := range prefs {
		prio[id] = i + 1
	}
	out := make([]mcp.Microphone, 0, len(devs))
	for _, d := range devs {
		out = append(out, mcp.Microphone{
			UID:       d.ID,
			Name:      d.Name,
			Transport: d.Transport,
			IsDefault: d.Default,
			Priority:  prio[d.ID],
		})
	}
	return out, nil
}

func (h mcpHost) TriggerSession(ctx context.Context, req mcp.TriggerRequest) (mcp.TriggerResult, error) {
	if h.a.triggerSvc == nil {
		return mcp.TriggerResult{}, errors.New("trigger service unavailable")
	}
	res, err := h.a.triggerSvc.Trigger(ctx, trigger.Request{
		Feature:        req.Feature,
		Action:         trigger.Action(req.Action),
		Device:         req.Device,
		TargetLanguage: req.TargetLanguage,
		Deliver:        req.Deliver,
		Source:         "mcp",
	})
	if err != nil {
		if errors.Is(err, session.ErrBusy) {
			return mcp.TriggerResult{}, mcp.ErrBusy
		}
		return mcp.TriggerResult{}, err
	}
	return mcp.TriggerResult{
		State:      res.State,
		Feature:    res.Feature,
		Microphone: mcpMicrophone(res.Device),
		Message:    res.Text,
	}, nil
}

func (h mcpHost) SessionStatus(_ context.Context) (mcp.SessionStatus, error) {
	if h.a.triggerSvc == nil {
		return mcp.SessionStatus{State: "idle"}, nil
	}
	st := h.a.triggerSvc.Status()
	return mcp.SessionStatus{
		State:      st.State,
		Feature:    st.Feature,
		Microphone: mcpMicrophone(st.Device),
		LastResult: st.Text,
		LastError:  st.Error,
	}, nil
}

func modelSource(m local.Model) string {
	if m.Remote {
		return "remote"
	}
	if strings.HasPrefix(m.ID, "apple:") {
		return "apple"
	}
	return "local"
}

func mcpMicrophone(d *ctlbridge.DeviceInfo) string {
	if d == nil {
		return ""
	}
	return cmp.Or(d.Name, d.ID)
}
