package doubao

import "testing"

func BenchmarkAudioPacket(b *testing.B) {
	f := Frame{Type: AudioOnlyRequest, Flags: FlagSeq, Compression: CompGzip, Seq: 2, Payload: make([]byte, 6400)}
	for i := range f.Payload {
		f.Payload[i] = byte(i)
	}
	var enc encoder
	b.ReportAllocs()
	for b.Loop() {
		if _, err := enc.encode(f); err != nil {
			b.Fatal(err)
		}
	}
}
