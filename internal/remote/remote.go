// Package remote puts the remote speech and language services the user
// set up (settings.Providers, internal/providers) beside the local models,
// behind the same seam: Services is a local.Services that lists the
// local models, then each ready remote service, and opens either
// (docs/remote-models.md). Sessions and pages keep asking local.Services.
//
// A remote service is never chosen automatically: its local.Model is
// Remote, which local.Choose skips for "" (automatic), so audio and text
// leave the Mac only for a feature whose model the user picked as a
// remote one (settings.RemoteID).
//
// Installed reads memory only (the settings' snapshot and the keys
// already read, Keys); ASR and LLM may block (the Keychain, the network):
// off the main thread.
//
// Imports: asr, llm, local, providers, settings.
package remote

import (
	"context"
	"net/http"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/llm"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/providers"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// Config is what Services needs.
type Config struct {
	// Local are the local models (the first in every list).
	Local local.Services
	// Settings is the settings' current snapshot (memory only).
	Settings func() settings.Settings
	// Keys are the services' keys (the Keychain, read once).
	Keys *Keys
	// Proxy is how requests reach the network now: the family's
	// network.proxy rule (nil, or a nil rule: the environment's). Called
	// for each open, off the main thread.
	Proxy func() asr.ProxyFunc
	// HTTP replaces the clients built on the proxy (tests).
	HTTP *http.Client
}

// Services is the local models and the ready remote services.
// Goroutine-safe.
type Services struct {
	cfg Config
}

var _ local.Services = (*Services)(nil)

// New is the services of cfg.
func New(cfg Config) *Services {
	if cfg.Local == nil {
		cfg.Local = local.NotInstalled{}
	}
	if cfg.Settings == nil {
		cfg.Settings = func() settings.Settings { return settings.Settings{} }
	}
	if cfg.Keys == nil {
		cfg.Keys = NewKeys(nil)
	}
	return &Services{cfg: cfg}
}

// Local is the local models it wraps.
func (s *Services) Local() local.Services { return s.cfg.Local }

// Installed appends the ready services in page order. Only key masks are
// consulted here; the Keychain is read when a session opens a service.
func (s *Services) Installed(kind local.Kind) []local.Model {
	out := s.cfg.Local.Installed(kind)
	for _, p := range providers.Ready(s.cfg.Settings(), providers.Kind(kind), s.cfg.Keys.Has) {
		out = append(out, model(kind, p))
	}
	return out
}

func model(kind local.Kind, p settings.Provider) local.Model {
	name, detail := providers.Describe(providers.Kind(kind), p)
	return local.Model{Kind: kind, ID: settings.RemoteID(p.ID), Name: name, Detail: detail, Remote: true}
}

func (s *Services) ASR(ctx context.Context, id string) (asr.Provider, local.Model, error) {
	return open(ctx, s.cfg, local.ASR, id, s.cfg.Local.ASR, providers.NewASR)
}

func (s *Services) LLM(ctx context.Context, id string) (local.Chat, local.Model, error) {
	return open(ctx, s.cfg, local.LLM, id, s.cfg.Local.LLM, newChat)
}

// Only an explicit, ready remote choice reaches the Keychain. A missing
// setup means Automatic; a key or client failure never changes service.
func open[T any](ctx context.Context, cfg Config, kind local.Kind, id string,
	onDevice func(context.Context, string) (T, local.Model, error),
	connect func(settings.Provider, providers.Env) (T, error),
) (T, local.Model, error) {
	pid, remote := settings.IsRemote(id)
	if !remote {
		return onDevice(ctx, id)
	}
	pk := providers.Kind(kind)
	p, ready := providers.Lookup(cfg.Settings(), pk, pid, cfg.Keys.Has)
	if !ready {
		return onDevice(ctx, "")
	}
	var zero T
	key, err := cfg.Keys.Get(providers.Account(pk, p.ID))
	if err != nil {
		return zero, local.Model{}, err
	}
	env := providers.Env{Key: key, HTTP: cfg.HTTP}
	if cfg.Proxy != nil {
		env.Proxy = cfg.Proxy()
	}
	c, err := connect(p, env)
	if err != nil {
		return zero, local.Model{}, err
	}
	return c, model(kind, p), nil
}

func newChat(p settings.Provider, env providers.Env) (local.Chat, error) {
	b, err := providers.NewLLM(p, env)
	if err != nil {
		return nil, err
	}
	return chat{c: &llm.Client{Backend: b, Retry: llm.RetryPolicy{MaxAttempts: 2}}, p: p}, nil
}

// chat is a remote language model with its setup's parameters.
type chat struct {
	c *llm.Client
	p settings.Provider
}

func (c chat) Chat(ctx context.Context, req llm.Request) (llm.Response, error) {
	providers.ChatParams(c.p, &req)
	return c.c.Chat(ctx, req)
}
