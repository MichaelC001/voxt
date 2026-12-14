package mimo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

func TestTranscribe(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "application/json" ||
			r.Header.Get("x-goog-api-key") != "" {
			t.Errorf("headers: %v", r.Header)
		}
		auth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":" 你好，世界。 "}}]}`)
	}))
	defer srv.Close()
	c, err := New(asr.Config{Endpoint: srv.URL + "/v1", Key: "sk-test"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Transcribe(context.Background(), asr.FileRequest{Audio: asr.Silence(100 * time.Millisecond), Format: "pcm", Lang: "zh-Hans"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != "你好，世界。" || r.Model != DefaultModel {
		t.Errorf("result %+v", r)
	}
	if auth != "Bearer sk-test" {
		t.Errorf("auth %q", auth)
	}
	if got["model"] != DefaultModel || got["asr_options"].(map[string]any)["language"] != "zh" {
		t.Errorf("body %v", got)
	}
	msgs := got["messages"].([]any)
	part := msgs[0].(map[string]any)["content"].([]any)[0].(map[string]any)
	if part["type"] != "input_audio" || !strings.HasPrefix(part["input_audio"].(map[string]any)["data"].(string), "data:audio/wav;base64,UklGR") {
		t.Errorf("audio part %v", part)
	}
}

func TestErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/silence/chat/completions" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"message":"no speech detected"}}`)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":{"message":"invalid api key"}}`)
	}))
	defer srv.Close()
	c, _ := New(asr.Config{Endpoint: srv.URL, Key: "sk-bad"})
	_, err := c.Transcribe(context.Background(), asr.FileRequest{Audio: asr.Silence(10 * time.Millisecond), Format: "pcm"})
	if asr.KindOf(err) != asr.KindAuth {
		t.Errorf("err %v, want auth", err)
	}
	// Unlike OpenAI and Gemini, MiMo treats a no-speech 400 as an error.
	quiet, err := New(asr.Config{Endpoint: srv.URL + "/silence", Key: "sk-test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := quiet.Transcribe(t.Context(), asr.FileRequest{}); asr.KindOf(err) != asr.KindProtocol {
		t.Errorf("silence: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Transcribe(ctx, asr.FileRequest{Audio: make([]byte, MaxBytes-43), Format: "pcm"}); asr.KindOf(err) != asr.KindAudio {
		t.Errorf("oversized PCM: %v", err)
	}
	if _, err := c.Transcribe(ctx, asr.FileRequest{Audio: make([]byte, 320), Format: "pcm"}); asr.KindOf(err) != asr.KindCancelled {
		t.Errorf("cancelled: %v", err)
	}
	if _, err := New(asr.Config{}); asr.KindOf(err) != asr.KindConfig {
		t.Errorf("no key: %v", err)
	}
	if _, err := New(asr.Config{Key: "k", Endpoint: "http://203.0.113.5/v1"}); err == nil {
		t.Error("plain http to a public address accepted")
	}
}

func TestLanguageAndEndpoint(t *testing.T) {
	for in, want := range map[string]string{"": "auto", "zh": "zh", "zh-Hans": "zh", "EN": "en", "ja": "auto"} {
		if got := Language(in); got != want {
			t.Errorf("Language(%q) = %q, want %q", in, got, want)
		}
	}
	if Endpoint("") != DefaultEndpoint || Endpoint("https://x/v1/") != "https://x/v1/chat/completions" || Endpoint("https://x/v1/chat/completions") != "https://x/v1/chat/completions" {
		t.Error("Endpoint")
	}
}

// Original encoder for byte comparisons and benchmarks.
func (c *Client) referenceBody(req asr.FileRequest) []byte {
	audio := req.Audio
	if req.Format == "pcm" {
		audio = asr.WAV(audio, req.SampleRate)
	}
	body, _ := json.Marshal(map[string]any{
		"model": c.model,
		"messages": []any{map[string]any{
			"role": "user",
			"content": []any{map[string]any{
				"type":        "input_audio",
				"input_audio": map[string]any{"data": "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(audio)},
			}},
		}},
		"asr_options": map[string]any{"language": Language(req.Lang)},
	})
	return body
}

func TestBodyBytes(t *testing.T) {
	c := &Client{model: "\"\\\n<&> 你好\u2028\xff"}
	for _, format := range []string{"", "wav", "pcm", " PCM "} {
		for _, size := range []int{0, 1, 2, 3, 3200} {
			req := asr.FileRequest{Audio: bytes.Repeat([]byte{0xff}, size), Format: format, Lang: "zh-Hans"}
			want := c.referenceBody(req)
			got := c.body(req)
			clear(req.Audio) // HTTP can still be reading the body after cancellation.
			if !bytes.Equal(got, want) {
				t.Fatalf("%q %d:\n%s\nwant %s", format, size, got, want)
			}
		}
	}
}

func BenchmarkFileBody5Min(b *testing.B) {
	c := &Client{model: DefaultModel}
	req := asr.FileRequest{Audio: asr.Silence(5 * time.Minute), Format: "pcm", Lang: "en"}
	b.Run("before", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			c.referenceBody(req)
		}
	})
	b.Run("after", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			c.body(req)
		}
	})
}
