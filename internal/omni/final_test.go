package omni

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// Both POSTs must send exactly the old buffered wire format. Omni
// rejects chunked uploads and requires the launch token on each request.
func TestAudioRequestReplay(t *testing.T) {
	fields := [][2]string{{"model", "fake"}, {"prompt", "Voxt\n你好"}}
	pcm := []byte{0, 1, 2, 3, '\r', '\n', 0xff, 0}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer token" || len(r.TransferEncoding) != 0 {
			t.Errorf("%s: unexpected method, auth or transfer encoding", r.URL.Path)
		}
		media, p, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		var want bytes.Buffer
		mp := multipart.NewWriter(&want)
		if err != nil || media != "multipart/form-data" || mp.SetBoundary(p["boundary"]) != nil {
			t.Error("invalid multipart Content-Type")
			return
		}
		for _, pair := range fields {
			mp.WriteField(pair[0], pair[1])
		}
		file, _ := mp.CreateFormFile("file", "audio.wav")
		file.Write(asr.WAV(pcm, sampleRate))
		mp.Close()
		got, err := io.ReadAll(r.Body)
		if err != nil || r.ContentLength != int64(want.Len()) || !bytes.Equal(got, want.Bytes()) {
			t.Errorf("%s: Content-Length %d, got %q, want %q, err %v", r.URL.Path, r.ContentLength, got, want.Bytes(), err)
		}
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/replay", http.StatusTemporaryRedirect)
		}
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)
	ep := endpoint{host: addr.IP.String(), port: addr.Port, token: "token"}
	req, release, err := ep.audioRequest(t.Context(), "/start", pcm, fields)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	resp, err := loopback.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Request.URL.Path != "/replay" {
		t.Fatalf("replay failed: %s at %s", resp.Status, resp.Request.URL.Path)
	}
}

// Simulate HTTP holding both an in-flight request and a replay beyond
// cancellation. Neither may access the caller's reused recording.
func TestAudioRequestRelease(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ep := endpoint{host: "127.0.0.1", port: 1234}
	pcm := bytes.Repeat([]byte{42}, 4096)
	req, release, err := ep.audioRequest(ctx, "/v1/vad/speech_timestamps", pcm, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer req.Body.Close()
	replay, err := req.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	defer replay.Close()
	// Stop the first reader inside the PCM; the replay hasn't started yet.
	if _, err := io.CopyN(io.Discard, req.Body, req.ContentLength/2); err != nil {
		t.Fatal(err)
	}
	cancel()
	release()
	clear(pcm)
	for _, body := range []io.Reader{req.Body, replay} {
		if _, err := io.ReadAll(body); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("late read: %v", err)
		}
	}
	if _, err := req.GetBody(); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("late replay: %v", err)
	}
}

// Include the loopback upload and the event stream, but not model inference.
func BenchmarkFinalLoopback(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n, err := io.Copy(io.Discard, r.Body); err != nil || n != r.ContentLength {
			b.Errorf("upload: %d of %d bytes, %v", n, r.ContentLength, err)
		}
		io.WriteString(w, "data: {\"type\":\"transcript.text.done\",\"text\":\"ok\"}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)
	l := &lease{p: &process{ep: endpoint{host: addr.IP.String(), port: addr.Port, model: "fake"}}}
	req := finalRequest{pcm: asr.Silence(30 * time.Second), language: "en", maxTokens: 800}
	b.ReportAllocs()
	for b.Loop() {
		if got, err := transcribe(b.Context(), l, req, time.Minute); err != nil || got.text != "ok" {
			b.Fatalf("transcribe: %+v, %v", got, err)
		}
	}
}

// Isolate preparation and reading the body, without server allocations.
func BenchmarkAudioRequest(b *testing.B) {
	ep := endpoint{host: "127.0.0.1", port: 1234, model: "fake", token: "token"}
	for _, tc := range []struct {
		name, path string
		duration   time.Duration
		fields     [][2]string
	}{
		{"Final60s", "/v1/audio/transcriptions", time.Minute, finalRequest{language: "en", maxTokens: 1600}.fields(ep.model)},
		{"VAD600s", "/v1/vad/speech_timestamps", 10 * time.Minute, [][2]string{{"threshold", "0.5"}}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			pcm := asr.Silence(tc.duration)
			b.ReportAllocs()
			for b.Loop() {
				req, release, err := ep.audioRequest(b.Context(), tc.path, pcm, tc.fields)
				if err != nil {
					b.Fatal(err)
				}
				n, err := io.CopyN(io.Discard, req.Body, req.ContentLength)
				req.Body.Close()
				release()
				if err != nil || n != req.ContentLength {
					b.Fatalf("read %d of %d bytes, %v", n, req.ContentLength, err)
				}
			}
		})
	}
}
