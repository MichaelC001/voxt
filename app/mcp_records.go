package main

// MCP access to the history and dictionary repositories.

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/mcp"
	"github.com/hehehai/VoxtMini/internal/store"
)

func (h mcpHost) ListHistory(ctx context.Context, req mcp.HistoryQuery) (mcp.HistoryPage, error) {
	offset := 0
	if req.Cursor != "" {
		if n, err := strconv.Atoi(req.Cursor); err == nil && n >= 0 {
			offset = n
		}
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	q := store.HistoryQuery{
		Kind:   store.Kind(req.Kind),
		Search: req.Query,
		Limit:  limit + 1,
		Offset: offset,
	}
	rows, err := h.a.lib.store.History().List(ctx, q)
	if err != nil {
		return mcp.HistoryPage{}, err
	}
	nextCursor := ""
	if len(rows) > limit {
		rows = rows[:limit]
		nextCursor = strconv.Itoa(offset + limit)
	}
	out := make([]mcp.HistoryItem, 0, len(rows))
	for _, e := range rows {
		preview := cmp.Or(e.Result, e.RawText)
		// Stop at the preview boundary even for very long transcripts.
		n := 0
		for i := range preview {
			if n == 120 {
				preview = preview[:i] + "…"
				break
			}
			n++
		}
		out = append(out, mcp.HistoryItem{
			ID:        e.ID,
			CreatedAt: e.CreatedAt,
			Kind:      string(e.Kind),
			Status:    string(e.Status),
			AppName:   e.AppName,
			Preview:   preview,
			HasAudio:  e.Audio != "",
		})
	}
	return mcp.HistoryPage{Entries: out, NextCursor: nextCursor}, nil
}

func (h mcpHost) GetHistory(ctx context.Context, id string) (mcp.HistoryDetail, error) {
	history := h.a.lib.store.History()
	e, err := history.Get(ctx, id)
	if err != nil {
		return mcp.HistoryDetail{}, mcpStoreError(err)
	}
	corrs := make([]mcp.Correction, 0, len(e.Corrections))
	for _, c := range e.Corrections {
		corrs = append(corrs, mcp.Correction{From: c.From, To: c.To})
	}
	fups, _ := history.FollowUps(ctx, id)
	outFups := make([]mcp.FollowUp, 0, len(fups))
	for _, f := range fups {
		outFups = append(outFups, mcp.FollowUp{Question: f.Question, Answer: f.Answer, At: f.At})
	}
	var audio *mcp.AudioMeta
	if e.Audio != "" {
		audio = &mcp.AudioMeta{
			HasAudio:   true,
			DurationMS: e.AudioMS,
			Path:       history.AudioPath(e.Audio),
		}
	}
	return mcp.HistoryDetail{
		ID:          e.ID,
		CreatedAt:   e.CreatedAt,
		Kind:        string(e.Kind),
		Status:      string(e.Status),
		Error:       e.Error,
		AppBundle:   e.AppBundle,
		AppName:     e.AppName,
		URLHost:     e.URLHost,
		RuleName:    e.RuleName,
		RawText:     e.RawText,
		SourceText:  e.SourceText,
		PromptText:  e.PromptText,
		Result:      e.Result,
		TargetLang:  e.TargetLang,
		Delivery:    e.Delivery,
		ASRModel:    e.ASRModel,
		LLMModel:    e.LLMModel,
		AudioMS:     e.AudioMS,
		ASRMS:       e.ASRMS,
		LLMMS:       e.LLMMS,
		TotalMS:     e.TotalMS,
		Corrections: corrs,
		FollowUps:   outFups,
		Audio:       audio,
	}, nil
}

func (h mcpHost) DeleteHistory(ctx context.Context, id string) error {
	if err := h.a.lib.store.History().Delete(ctx, id); err != nil {
		return mcpStoreError(err)
	}
	h.a.post(h.a.historyChanged)
	return nil
}

func (h mcpHost) ListTerms(ctx context.Context, search, category string) ([]mcp.Term, error) {
	terms, err := h.a.lib.store.Dictionary().List(ctx, search)
	if err != nil {
		return nil, err
	}
	out := make([]mcp.Term, 0, len(terms))
	for _, t := range terms {
		if category != "" && t.Category != category {
			continue
		}
		out = append(out, mcpTermFromStore(t))
	}
	return out, nil
}

func (h mcpHost) ListCategories(ctx context.Context) ([]mcp.Category, error) {
	cats, err := h.a.lib.store.Dictionary().Categories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]mcp.Category, 0, len(cats))
	for _, c := range cats {
		out = append(out, mcp.Category{ID: c.ID, Name: c.Name})
	}
	return out, nil
}

func (h mcpHost) UpsertTerms(ctx context.Context, terms []mcp.TermInput) ([]mcp.Term, error) {
	now := time.Now()
	dict := h.a.lib.store.Dictionary()
	out := make([]mcp.Term, 0, len(terms))
	for _, in := range terms {
		id := strings.TrimSpace(in.ID)
		var existing store.Term
		if id != "" {
			existing, _ = dict.Get(ctx, id)
		} else {
			id = newMCPID("term")
		}
		enabled := existing.ID == "" || existing.Enabled
		if in.Enabled != nil {
			enabled = *in.Enabled
		}
		st := store.Term{
			ID:        id,
			Term:      strings.TrimSpace(in.Spelling),
			Aliases:   in.Hints,
			Note:      existing.Note,
			Enabled:   enabled,
			Category:  in.Category,
			Group:     in.Group,
			CreatedAt: cmp.Or(existing.CreatedAt, now),
			UpdatedAt: now,
		}
		if err := dict.Put(ctx, st); err != nil {
			return nil, err
		}
		out = append(out, mcpTermFromStore(st))
	}
	h.a.post(h.a.loadDict)
	return out, nil
}

func (h mcpHost) DeleteTerm(ctx context.Context, id string) error {
	if err := h.a.lib.store.Dictionary().Delete(ctx, id); err != nil {
		return mcpStoreError(err)
	}
	h.a.post(h.a.loadDict)
	return nil
}

func (h mcpHost) UpsertCategory(ctx context.Context, in mcp.CategoryInput) (mcp.Category, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = newMCPID("cat")
	}
	cat := store.Category{ID: id, Name: strings.TrimSpace(in.Name), CreatedAt: time.Now()}
	if err := h.a.lib.store.Dictionary().PutCategory(ctx, cat); err != nil {
		return mcp.Category{}, err
	}
	h.a.post(h.a.loadDict)
	return mcp.Category{ID: cat.ID, Name: cat.Name}, nil
}

func mcpTermFromStore(t store.Term) mcp.Term {
	return mcp.Term{
		ID:       t.ID,
		Spelling: t.Term,
		Hints:    append([]string(nil), t.Aliases...),
		Category: t.Category,
		Group:    t.Group,
		Enabled:  t.Enabled,
		Uses:     t.Uses,
	}
}

func newMCPID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + "_" + hex.EncodeToString(b[:])
}

func mcpStoreError(err error) error {
	if errors.Is(err, core.ErrNotFound) {
		return mcp.ErrNotFound
	}
	return err
}
