package llm

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
)

// Transports: how a backend talks to its service (Preset.Transport,
// BackendInfo.Transport).
const (
	TransportOpenAI    = "openai"    // OpenAI-compatible chat completions
	TransportAnthropic = "anthropic" // the Anthropic Messages API
	TransportResponses = "responses" // the OpenAI Responses API (ProviderConfig.API "responses")
)

// NewBackend builds the HTTP backend of a remote service (remote models,
// docs/remote-models.md): its preset's transport, or the Responses API
// when cfg.API asks for it, over client (the family's proxy) with the key
// from secrets. Only SkillRewrite can use web search, and only when
// cfg.WebSearch is set and the transport supports it.
func NewBackend(cfg ProviderConfig, client *http.Client, secrets Secrets) (Backend, error) {
	p, err := cfg.Resolve()
	if err != nil {
		return nil, err
	}
	return newHTTPBackend(p, client, secrets, cfg.WebSearch)
}

// NewBackendWithKey is NewBackend with a single key, scoped to the resolved
// preset's secret name (including shared names and custom setups).
func NewBackendWithKey(cfg ProviderConfig, client *http.Client, key string) (Backend, error) {
	p, err := cfg.Resolve()
	if err != nil {
		return nil, err
	}
	return newHTTPBackend(p, client, StaticSecrets{p.SecretName(): key}, cfg.WebSearch)
}

func newHTTPBackend(p Preset, client *http.Client, secrets Secrets, webSearch bool) (Backend, error) {
	switch p.Transport {
	case TransportOpenAI, TransportResponses:
	case TransportAnthropic:
		p.JSONMode = JSONPromptMode
		if p.Auth == "" {
			p.Auth = AuthXAPIKey
		}
		if p.Headers["anthropic-version"] == "" {
			h := make(map[string]string, len(p.Headers)+1)
			maps.Copy(h, p.Headers)
			h["anthropic-version"] = AnthropicVersion
			p.Headers = h
		}
	default:
		return nil, newErr(CodeConfig, "provider", p.ID, "field", "transport")
	}
	return &httpTransport{
		preset: p, client: client, secrets: secrets,
		search: webSearch && SearchSupported(p, ""),
	}, nil
}

// ModelInfo is one entry of a remote service's model list.
type ModelInfo struct {
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"` // a display name, when the service gives one
	OwnedBy       string `json:"ownedBy,omitempty"`
	ContextLength int    `json:"contextLength,omitempty"`
}

// ModelLister is a backend that lists its service's models (every remote
// backend NewBackend returns).
type ModelLister interface {
	Models(ctx context.Context) ([]ModelInfo, error)
}

// Models lists the provider's models (GET {base}/models), or the preset's
// static list.
func (o *httpTransport) Models(ctx context.Context) ([]ModelInfo, error) {
	if o.preset.ModelsPath == "" {
		return staticModels(o.preset), nil
	}
	url := o.preset.BaseURL + o.preset.ModelsPath
	anthropic := o.preset.Transport == TransportAnthropic
	if anthropic {
		url += "?limit=1000"
	}
	resp, err := o.send(ctx, http.MethodGet, url, nil, "", 0)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	decode := func(dst any) error {
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(dst); err != nil {
			e := newErr(CodeBadResponse, "provider", o.preset.ID, "detail", "models")
			e.Err = err
			return e
		}
		return nil
	}
	if anthropic {
		var r struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := decode(&r); err != nil {
			return nil, err
		}
		out := make([]ModelInfo, len(r.Data))
		for i, m := range r.Data {
			out[i] = ModelInfo{ID: m.ID, OwnedBy: "anthropic"}
		}
		return out, nil
	}
	var r struct {
		Data []struct {
			ID            string `json:"id"`
			OwnedBy       string `json:"owned_by"`
			ContextLength int    `json:"context_length"`
		} `json:"data"`
	}
	if err := decode(&r); err != nil {
		return nil, err
	}
	out := make([]ModelInfo, 0, len(r.Data))
	for _, m := range r.Data {
		out = append(out, ModelInfo{ID: strings.TrimPrefix(m.ID, "models/"), OwnedBy: m.OwnedBy, ContextLength: m.ContextLength})
	}
	return out, nil
}

func staticModels(p Preset) []ModelInfo {
	out := make([]ModelInfo, len(p.Models))
	for i, m := range p.Models {
		out[i] = ModelInfo{ID: m}
	}
	return out
}
