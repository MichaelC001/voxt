package main

// App enhancement rules shared by MCP tools, active sessions and the UI.

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/mcp"
)

func (h mcpHost) ListAppGroups(_ context.Context) ([]mcp.AppGroup, error) {
	if h.a.aeBook == nil {
		return nil, nil
	}
	groups := h.a.aeBook.get().Groups
	out := make([]mcp.AppGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, mcpAppGroupFromCtx(g))
	}
	return out, nil
}

func (h mcpHost) UpsertAppGroup(ctx context.Context, in mcp.AppGroupInput) (mcp.AppGroup, error) {
	if h.a.aeBook == nil {
		return mcp.AppGroup{}, errors.New("app enhancement unavailable")
	}
	rules := h.a.aeBook.get()
	rules.Groups = slices.Clone(rules.Groups)
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = newMCPID("grp")
	}
	enabled := in.Enabled == nil || *in.Enabled
	apps := make([]appctx.App, 0, len(in.Apps))
	for _, b := range in.Apps {
		if b = strings.TrimSpace(b); b != "" {
			apps = append(apps, appctx.App{BundleID: b})
		}
	}
	feats := appctx.DefaultFeatures
	if len(in.Features) > 0 {
		feats = appctx.Features{}
		for _, f := range in.Features {
			switch strings.ToLower(strings.TrimSpace(f)) {
			case appctx.Transcribe:
				feats.Transcribe = true
			case appctx.Translate:
				feats.Translate = true
			case appctx.Rewrite:
				feats.Rewrite = true
			}
		}
	}
	grp := appctx.Group{
		ID:       id,
		Name:     strings.TrimSpace(in.Name),
		Enabled:  enabled,
		Prompt:   in.Prompt,
		Apps:     apps,
		URLs:     append([]string(nil), in.Domains...),
		AutoKey:  strings.TrimSpace(in.AfterKey),
		Features: feats,
	}
	if i := mcpGroupIndex(rules, id); i >= 0 {
		rules.Groups[i] = grp
	} else {
		rules.Groups = append(rules.Groups, grp)
	}
	if err := h.saveMCPGroups(ctx, rules.Normalized()); err != nil {
		return mcp.AppGroup{}, err
	}
	return mcpAppGroupFromCtx(grp), nil
}

func mcpGroupIndex(rules appctx.Rules, id string) int {
	return slices.IndexFunc(rules.Groups, func(g appctx.Group) bool { return g.ID == id })
}

func (h mcpHost) DeleteAppGroup(ctx context.Context, id string) error {
	if h.a.aeBook == nil {
		return mcp.ErrNotFound
	}
	rules := h.a.aeBook.get()
	rules.Groups = slices.Clone(rules.Groups)
	idx := mcpGroupIndex(rules, id)
	if idx < 0 {
		return mcp.ErrNotFound
	}
	rules.Groups = slices.Delete(rules.Groups, idx, idx+1)
	return h.saveMCPGroups(ctx, rules)
}

func (h mcpHost) saveMCPGroups(ctx context.Context, rules appctx.Rules) error {
	h.a.aeBook.set(rules)
	if err := h.a.aeBook.save(ctx, h.a.lib.store.Documents()); err != nil {
		return err
	}
	h.a.post(func() {
		h.a.aeRules = cloneRules(rules)
		h.a.syncTrees()
	})
	return nil
}

func mcpAppGroupFromCtx(g appctx.Group) mcp.AppGroup {
	apps := make([]string, 0, len(g.Apps))
	for _, a := range g.Apps {
		apps = append(apps, a.BundleID)
	}
	var feats []string
	for _, feature := range []string{appctx.Transcribe, appctx.Translate, appctx.Rewrite} {
		if g.Features.Has(feature) {
			feats = append(feats, feature)
		}
	}
	return mcp.AppGroup{
		ID:       g.ID,
		Name:     g.Name,
		Enabled:  g.Enabled,
		Apps:     apps,
		Domains:  append([]string(nil), g.URLs...),
		Prompt:   g.Prompt,
		AfterKey: g.AutoKey,
		Features: feats,
	}
}
