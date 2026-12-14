package asr

import "testing"

func BenchmarkRechunk(b *testing.B) {
	frame := make([]byte, BytesPerSecond/10)
	r := Rechunk{Size: len(frame)}
	b.ReportAllocs()
	for b.Loop() {
		r.Add(frame)
	}
}

func BenchmarkWAV(b *testing.B) {
	pcm := make([]byte, BytesPerSecond/10)
	b.ReportAllocs()
	for b.Loop() {
		WAV(pcm, 0)
	}
}
