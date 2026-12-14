package main

import (
	"fmt"
	"testing"

	"github.com/hehehai/VoxtMini/internal/store"
)

func BenchmarkDictionaryRows(b *testing.B) {
	a := &app{}
	for i := range 1000 {
		name := fmt.Sprintf("Term %d", i)
		a.dv.list = append(a.dv.list, store.Term{ID: name, Term: name, Uses: i % 20})
	}
	a.dv.byUse = true
	a.dictItems()
	b.ReportAllocs()
	for b.Loop() {
		a.dictItems()
	}
}
