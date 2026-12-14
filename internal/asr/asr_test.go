package asr_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/privnet"
)

// A 16-bit mono file at 8 kHz, including both size fields and the byte
// rate (which ReadWAV does not check). The upload must snapshot its PCM.
func TestPCMUpload(t *testing.T) {
	req := asr.FileRequest{Audio: []byte{1, 2}, Format: "pcm", SampleRate: 8000}
	want := []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x40\x1f\x00\x00\x80\x3e\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x01\x02")
	body, _ := req.Multipart("audio.wav", "audio/wav", nil, nil)
	req.Audio[0] = 0
	if req.FileSize() != len(want) || !bytes.Contains(body, want) {
		t.Fatalf("upload: %q", body)
	}
}

func TestWAVAndFrames(t *testing.T) {
	pcm := make([]byte, 3200*3+100)
	for i := range pcm {
		pcm[i] = byte(i)
	}
	got, rate, ch, err := asr.ReadWAV(asr.WAV(pcm, 0))
	if err != nil || rate != 16000 || ch != 1 || !bytes.Equal(got, pcm) {
		t.Fatalf("round trip: %v %d %d %d", err, rate, ch, len(got))
	}
	if _, _, _, err := asr.ReadWAV([]byte("RIFF0000WAVE")); err == nil {
		t.Error("no data chunk accepted")
	}
	if d := asr.Duration(asr.Silence(2*time.Second), 0); d != 2*time.Second {
		t.Errorf("duration %v", d)
	}
	fr := asr.Frames(pcm, 100*time.Millisecond, 0)
	if len(fr) != 4 || len(fr[0]) != 3200 || len(fr[3]) != 100 {
		t.Errorf("frames %d", len(fr))
	}
	r := asr.Rechunk{Size: 6400}
	var n int
	for _, f := range fr {
		for _, full := range r.Add(f) {
			n++
			if len(full) != 6400 {
				t.Errorf("frame of %d", len(full))
			}
		}
	}
	if rest := r.Rest(); n != 1 || len(rest) != 3200+100 {
		t.Errorf("%d full, rest %d", n, len(rest))
	}
}

func TestHTTPErrorKinds(t *testing.T) {
	for _, tc := range []struct {
		status int
		msg    string
		kind   asr.Kind
		retry  bool
	}{
		{401, "invalid key", asr.KindAuth, false},
		{403, "Arrearage: the account is overdue", asr.KindQuota, false},
		{403, "forbidden", asr.KindAuth, false},
		{429, "rate limit", asr.KindQuota, true},
		{429, "insufficient_quota", asr.KindQuota, false},
		{413, "too big", asr.KindAudio, false},
		{400, "audio duration too long", asr.KindAudio, false},
		{400, "model foo does not exist", asr.KindConfig, false},
		{400, "bad field", asr.KindProtocol, false},
		{404, "", asr.KindConfig, false},
		{502, "", asr.KindServer, true},
	} {
		e := asr.HTTPError("p", tc.status, "", tc.msg)
		if e.Kind != tc.kind || e.Retryable != tc.retry {
			t.Errorf("%d %q: %s retry %v", tc.status, tc.msg, e.Kind, e.Retryable)
		}
	}
	e := asr.HTTPError("p", 401, "", "x")
	if !errors.Is(e, &asr.Error{Kind: asr.KindAuth}) || errors.Is(e, &asr.Error{Kind: asr.KindQuota}) {
		t.Error("Is by kind")
	}
	if c, m := asr.ErrorBody([]byte(`{"header":{"event":"task-failed","error_code":"InvalidApiKey","error_message":"Invalid API-key provided."}}`)); c != "InvalidApiKey" || m != "Invalid API-key provided." {
		t.Errorf("dashscope body %q %q", c, m)
	}
	if c, m := asr.ErrorBody([]byte(`{"code":45000001,"message":"bad"}`)); c != "45000001" || m != "bad" {
		t.Errorf("code body %q %q", c, m)
	}
}

// fakeStreamer echoes how many bytes it got as partials.
type fakeStreamer struct{ fail error }

func (fakeStreamer) Caps() asr.Caps { return asr.Caps{Stream: true} }

func (f fakeStreamer) Open(ctx context.Context, req asr.StreamRequest) (asr.Stream, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	s := &fakeStream{ev: make(chan asr.Event, 100)}
	return s, nil
}

type fakeStream struct {
	ev chan asr.Event
	n  int
}

func (s *fakeStream) Send(p []byte) error {
	s.n += len(p)
	s.ev <- asr.Event{Kind: asr.EventPartial, Text: strings.Repeat("a", s.n/3200)}
	return nil
}
func (s *fakeStream) Finish() error {
	s.ev <- asr.Event{Kind: asr.EventFinal, Text: "done", Result: asr.Result{Model: "m"}}
	close(s.ev)
	return nil
}
func (s *fakeStream) Close()                   {}
func (s *fakeStream) Events() <-chan asr.Event { return s.ev }

func TestStreamAll(t *testing.T) {
	var partials []string
	res, err := asr.StreamAll(context.Background(), fakeStreamer{}, asr.StreamRequest{}, asr.Silence(500*time.Millisecond),
		asr.Feed{OnPartial: func(s string) { partials = append(partials, s) }})
	if err != nil || res.Text != "done" || res.Model != "m" || len(partials) != 5 || partials[4] != "aaaaa" {
		t.Fatalf("%v %+v %q", err, res, partials)
	}
	start := time.Now()
	if _, err := asr.StreamAll(context.Background(), fakeStreamer{}, asr.StreamRequest{}, asr.Silence(300*time.Millisecond), asr.Feed{Pace: 2}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 100*time.Millisecond {
		t.Errorf("paced feed took %v", d)
	}
	want := &asr.Error{Kind: asr.KindAuth}
	if _, err := asr.Recognize(context.Background(), fakeStreamer{fail: want}, nil, "", nil, "", asr.Feed{}); err != want {
		t.Errorf("open error %v", err)
	}
}

func TestNoSpeech(t *testing.T) {
	for _, tc := range []struct {
		code, detail string
		want         bool
	}{
		{"", "no speech found", true},
		{"request_params_invalid", "No speech found", true},
		{"NO_VALID_AUDIO_ERROR", "", true},
		{"", "no valid audio", true},
		{"", "Speech not detected in the audio", true},
		{"", "invalid model", false},
		{"", "audio too long", false},
		{"InternalError", "", false},
	} {
		if got := asr.NoSpeech(tc.code, tc.detail); got != tc.want {
			t.Errorf("NoSpeech(%q, %q) = %v", tc.code, tc.detail, got)
		}
	}
}

// TestClientsRedirects: the remote services' clients follow no redirect
// to another host (where their keys would go too).
func TestClientsRedirects(t *testing.T) {
	var leaked atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Add(1) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	for name, c := range map[string]*http.Client{"http": asr.NewHTTPClient(nil, 0), "ws": asr.WSClient(nil)} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		req.Header.Set("x-api-key", "sk-secret")
		if _, err := c.Do(req); !errors.Is(err, core.ErrRedirect) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if leaked.Load() != 0 {
		t.Error("a request reached the other host")
	}
}

// TestClientsPlain: the clients' plain requests reach this Mac (by name
// too) but never a public address (privnet.Guard), WebSocket handshakes
// included.
func TestClientsPlain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	for name, c := range map[string]*http.Client{"http": asr.NewHTTPClient(nil, 0), "ws": asr.WSClient(nil)} {
		resp, err := c.Get("http://localhost:" + port + "/v1")
		if err != nil {
			t.Errorf("%s: loopback: %v", name, err)
		} else {
			resp.Body.Close()
		}
		if _, err := c.Get("http://203.0.113.5:" + port + "/v1"); !errors.Is(err, privnet.ErrPublic) {
			t.Errorf("%s: public: %v", name, err)
		}
	}
}
