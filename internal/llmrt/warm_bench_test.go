package llmrt

import (
	"os"
	"testing"

	"github.com/hehehai/VoxtMini/internal/llmrt/llmrttest"
)

// BenchmarkWarmResident measures the Go side of refreshing a warm model,
// including any stdio round trips to a fake child. No inference or disk
// lookup. Alternating the paths of one catalogue ID must miss every time.
func BenchmarkWarmResident(b *testing.B) {
	for _, name := range []string{"same", "switch"} {
		b.Run(name, func(b *testing.B) {
			self, err := os.Executable()
			if err != nil {
				b.Fatal(err)
			}
			rt := New(Config{Bin: self, Env: llmrttest.Env("load-ms=0")})
			defer rt.Stop()
			profile, _ := Lookup(Fast)
			first := NewBackend(rt, profile, "snapshot-a")
			second := first
			if name == "switch" {
				second = NewBackend(rt, profile, "snapshot-b")
			}
			ctx := b.Context()
			if err := first.Warm(ctx); err != nil {
				b.Fatal(err)
			}
			p := rt.proc
			before := p.ids.Load()
			b.ReportAllocs()
			for b.Loop() {
				if err := second.Warm(ctx); err != nil {
					b.Fatal(err)
				}
				first, second = second, first
			}
			calls := p.ids.Load() - before
			if name == "switch" && calls != int64(b.N) {
				b.Fatalf("only %d of %d model switches reached the process", calls, b.N)
			}
			b.ReportMetric(float64(calls)/float64(b.N), "RPC/op")
		})
	}
}
