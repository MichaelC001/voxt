package providers

import (
	"net/http"
	"testing"

	"github.com/hehehai/VoxtMini/internal/settings"
)

// BenchmarkOpenLLM measures the setup and key binding for an explicitly
// selected remote model, not Keychain access or network I/O.
func BenchmarkOpenLLM(b *testing.B) {
	env := Env{Key: "test", HTTP: new(http.Client)}
	for _, id := range []string{"openai", "deepseek", "anthropic"} {
		b.Run(id, func(b *testing.B) {
			p := settings.Provider{ID: id, Enabled: true, ExtraBody: `{"temperature":0.2}`}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := NewLLM(p, env); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
