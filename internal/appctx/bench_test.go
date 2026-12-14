package appctx

import (
	"fmt"
	"testing"
)

func BenchmarkGroupNormalize(b *testing.B) {
	var g Group
	for i := range 100 {
		g.URLs = append(g.URLs, fmt.Sprintf("example.org/path/%d", i))
	}
	b.ReportAllocs()
	for b.Loop() {
		g.Normalized()
	}
}

func BenchmarkBrowserLookup(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		IsBrowser("org.example.editor", nil)
	}
}
