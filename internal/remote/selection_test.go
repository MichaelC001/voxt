package remote

import (
	"errors"
	"testing"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/settings"
)

// Even if a private endpoint is the only ready service, Automatic and
// stale selections must not open it. Listing uses the cached masks only.
func TestOnlyRemoteIsNotAutomatic(t *testing.T) {
	s := settings.Defaults()
	p := settings.Provider{ID: "openai", Enabled: true, Endpoint: "http://100.88.1.2:3425/v1"}
	s.Providers.ASR = []settings.Provider{p}
	s.Providers.LLM = []settings.Provider{p}
	ring := &memRing{keys: map[string]string{"asr.openai": "speech", "llm.openai": "language"}}
	keys := NewKeys(ring)
	if err := keys.Load([]string{"asr.openai", "llm.openai"}); err != nil {
		t.Fatal(err)
	}
	ring.err = errors.New("unexpected key read")
	svc := New(Config{Settings: func() settings.Settings { return s }, Keys: keys, Proxy: func() asr.ProxyFunc {
		t.Fatal("resolved a proxy without an explicit, ready selection")
		return nil
	}})
	for _, kind := range []local.Kind{local.ASR, local.LLM} {
		list := svc.Installed(kind)
		if len(list) != 1 || !list[0].Remote || list[0].ID != settings.RemoteID(p.ID) {
			t.Fatalf("%s: expected one ready remote model, got %+v", kind, list)
		}
		for _, id := range []string{"", "missing", settings.RemoteID("missing")} {
			if m, ok := local.Choose(list, id); ok {
				t.Fatalf("%s %q selected %+v", kind, id, m)
			}
		}
	}
	s.Providers.ASR[0].Enabled, s.Providers.LLM[0].Enabled = false, false
	for _, id := range []string{"", settings.RemoteID(p.ID), settings.RemoteID("missing")} {
		if _, _, err := svc.ASR(t.Context(), id); !errors.Is(err, local.ErrNotInstalled) {
			t.Errorf("speech %q: %v", id, err)
		}
		if _, _, err := svc.LLM(t.Context(), id); !errors.Is(err, local.ErrNotInstalled) {
			t.Errorf("language %q: %v", id, err)
		}
	}
}
