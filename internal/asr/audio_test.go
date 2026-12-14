package asr

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestWriteWAV(t *testing.T) {
	pcm := []byte{1, 2, 3, 4, 5, 6}
	var buf bytes.Buffer
	if err := WriteWAV(&buf, bytes.NewReader(pcm), len(pcm), 8000); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), WAV(pcm, 8000)) {
		t.Fatal("streamed WAV differs from the whole recording")
	}
	for _, limit := range []int{0, wavHeaderSize, wavHeaderSize + 3} {
		w := &limitedWAVWriter{left: limit}
		if err := WriteWAV(w, bytes.NewReader(pcm), len(pcm), 0); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("short write after %d bytes: %v", limit, err)
		}
	}
}

type limitedWAVWriter struct{ left int }

func (w *limitedWAVWriter) Write(p []byte) (int, error) {
	n := min(len(p), w.left)
	w.left -= n
	return n, nil
}
