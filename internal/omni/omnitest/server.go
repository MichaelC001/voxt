package omnitest

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// fileOnly are the servers without the realtime API, by binary name, and
// the kind each serves.
var fileOnly = map[string]string{"whisper_server": "whisper"}

// speechRMS is the level over which the fake hears speech (-34 dBFS).
const speechRMS = 0.02

// Main runs the fake server and exits.
func Main() {
	o := opts()
	args := os.Args[1:]
	// The runtime probes without a model. The native parser stops at an
	// unknown cache flag before reading the probe's invalid descriptor.
	if arg(args, "--model-directory") == os.DevNull {
		record(o, Record{Event: "probe", Args: args})
		if o.Mode == ModeProbeFail && arg(args, "--auth-token-fd") != "" {
			os.Exit(1)
		}
	}
	if limit := arg(args, "--cache-limit-mb"); limit != "" {
		if o.Older || o.NoCache {
			fmt.Fprintf(os.Stderr, "%s: unknown argument --cache-limit-mb\n", os.Args[0])
			os.Exit(2)
		}
		if mb, err := strconv.Atoi(limit); err != nil || mb < -1 {
			fmt.Fprintln(os.Stderr, "--cache-limit-mb must be 0 to 1073741824, or -1 for MLX's limit")
			os.Exit(2)
		}
	}
	fd := arg(args, "--auth-token-fd")
	if fd != "" && (o.Older || o.NoToken) {
		fmt.Fprintf(os.Stderr, "%s: unknown argument --auth-token-fd\n", os.Args[0])
		os.Exit(2)
	}
	if fd != "" && fd != "0" {
		fmt.Fprintln(os.Stderr, "--auth-token-fd must be an open file descriptor: Bad file descriptor")
		os.Exit(2)
	}
	stdin := bufio.NewScanner(os.Stdin)
	token := ""
	if fd != "" {
		if stdin.Scan() {
			token = stdin.Text()
		}
		if len(token) < 32 {
			fmt.Fprintln(os.Stderr, "--auth-token-fd must give a token of 32 to 512 characters")
			os.Exit(2)
		}
	}
	// A file-only server (whisper_server and its siblings) serves one kind
	// and refuses the live preview's flags, as the real ones do.
	bin := filepath.Base(os.Args[0])
	kind := arg(args, "--model-kind")
	if fileOnly[bin] != "" {
		if kind != fileOnly[bin] {
			fmt.Fprintf(os.Stderr, "%s: only --model-kind %s is served\n", bin, fileOnly[bin])
			os.Exit(2)
		}
		for i := 0; i < len(args); i++ {
			switch args[i] {
			case "--supervised":
			case "--model-kind", "--model-directory", "--model-path", "--host", "--port", "--startup-timeout-s", "--model-name", "--auth-token-fd":
				i++
			default:
				fmt.Fprintf(os.Stderr, "%s: unknown argument %s\n", bin, args[i])
				os.Exit(2)
			}
		}
	}
	record(o, Record{Event: "launch", Args: args, Binary: bin})
	emit := func(v map[string]any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(os.Stdout, "%s\n", b)
	}
	switch o.Mode {
	case ModeFail:
		emit(map[string]any{"event": "failed", "reason": "model load failed: fake"})
		os.Exit(1)
	case ModeHang:
		for {
			time.Sleep(time.Hour) // (a bare select{} is a deadlock to the runtime)
		}
	}
	if arg(args, "--model-directory") == "" {
		fmt.Fprintln(os.Stderr, "--model-path is required")
		os.Exit(2)
	}
	time.Sleep(o.Load)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		emit(map[string]any{"event": "failed", "reason": err.Error()})
		os.Exit(1)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "healthy", "running": true})
	})
	if kind == "silero_vad" {
		mux.HandleFunc("/v1/vad/speech_timestamps", func(w http.ResponseWriter, r *http.Request) { timestamps(o, w, r) })
		mux.HandleFunc("/v1/vad/stream", func(w http.ResponseWriter, r *http.Request) { vadStream(o, w, r) })
	} else {
		mux.HandleFunc("/v1/audio/transcriptions", func(w http.ResponseWriter, r *http.Request) { final(o, kind, w, r) })
		if fileOnly[bin] == "" {
			mux.HandleFunc("/v1/realtime", func(w http.ResponseWriter, r *http.Request) { realtime(o, w, r) })
		}
	}
	go func() { _ = http.Serve(ln, guard(token, mux)) }()
	emit(map[string]any{"event": "ready", "host": "127.0.0.1", "port": ln.Addr().(*net.TCPAddr).Port,
		"model_name": "fake-" + kind, "server_pid": os.Getpid(), "startup_s": 0.01})
	for stdin.Scan() {
		if strings.Contains(stdin.Text(), `"shutdown"`) {
			record(o, Record{Event: "shutdown"})
			emit(map[string]any{"event": "stopped"})
			os.Exit(0)
		}
	}
	os.Exit(0) // stdin closed: the owner is gone
}

// guard refuses what the real server's guard refuses: an Origin header
// (403) and, with a token, a request without "Bearer <token>" (401).
func guard(token string, next http.Handler) http.Handler {
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Origin") != "":
			http.Error(w, "Requests from web pages are refused.", http.StatusForbidden)
		case token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1:
			http.Error(w, "Unauthorized.", http.StatusUnauthorized)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// finals counts the Finals this server answered.
var finals atomic.Int32

// final answers a transcription: heartbeats while it "decodes", then the
// done event with the generation metadata.
func final(o Opts, kind string, w http.ResponseWriter, r *http.Request) {
	n := int(finals.Add(1))
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		http.Error(w, `{"detail":"bad form"}`, http.StatusBadRequest)
		return
	}
	fields := map[string]string{}
	for k, v := range r.MultipartForm.Value {
		fields[k] = v[0]
	}
	if token, ok := fields["realtime_session"]; ok {
		fields["realtime_session"] = "mismatch"
		if token != "" && token == o.RealtimeSession {
			fields["realtime_session"] = "match"
		}
	}
	samples := 0
	if f, _, err := r.FormFile("file"); err == nil {
		b, _ := io.ReadAll(f)
		samples = max(len(b)-44, 0) / 2
	}
	record(o, Record{Event: "final", Fields: fields, Samples: samples})
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	flush := func() {
		if fl != nil {
			fl.Flush()
		}
	}
	flush()
	switch o.Mode {
	case ModeStall:
		<-r.Context().Done()
		return
	case ModeCrashFinal:
		os.Exit(3)
	}
	for end := time.Now().Add(o.Delay); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		_, _ = io.WriteString(w, ":\n\n")
		flush()
	}
	if o.Mode == ModeError || o.FailFrom > 0 && n >= o.FailFrom {
		_, _ = io.WriteString(w, `data: {"type":"error","error":{"type":"server_error","code":"transcription_failed","message":"Transcription failed."}}`+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		return
	}
	// Qwen3-ASR reports the language it detected; whisper_server only
	// the one it was given (null when it detected).
	var language any = fields["language"]
	if fields["language"] == "" {
		language = "Chinese"
		if kind != "qwen3_asr" {
			language = nil
		}
	}
	text := strings.ReplaceAll(o.Text, "{n}", strconv.Itoa(n))
	if o.Echo && fields["prompt"] != "" {
		text += strings.Join(strings.Split(fields["prompt"], "\n"), "，") + "。"
	}
	done, _ := json.Marshal(map[string]any{"type": "transcript.text.done", "text": text,
		"generation_metadata": map[string]any{"generated_token_count": 10, "language": language, "finish_reason": "stop"}})
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", done)
	flush()
}

// realtime is a manual-turn session: a partial after the first 100 ms of
// audio and then each second, the final segment on commit.
func realtime(o Opts, w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx := r.Context()
	idx := 0
	send := func(v map[string]any) {
		idx++
		v["event_index"] = idx
		b, _ := json.Marshal(v)
		_ = c.Write(ctx, websocket.MessageText, b)
	}
	samples, next, language := 0, 1600, ""
	defer func() {
		record(o, Record{Event: "live", Samples: samples, Fields: map[string]string{"language": language}})
	}()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		var ev struct {
			Type    string         `json:"type"`
			Audio   string         `json:"audio"`
			Session map[string]any `json:"session"`
		}
		_ = json.Unmarshal(b, &ev)
		switch ev.Type {
		case "session.update":
			language, _ = ev.Session["language"].(string)
			ack := map[string]any{"type": "transcription_session.updated"}
			if o.RealtimeSession != "" {
				ack["realtime_session"] = o.RealtimeSession
			}
			send(ack)
		case "input_audio_buffer.append":
			pcm, err := base64.StdEncoding.DecodeString(ev.Audio)
			if err != nil {
				send(map[string]any{"type": "error", "error": map[string]any{"code": "invalid_audio"}})
				continue
			}
			samples += len(pcm) / 2
			if samples >= next {
				next = samples + 16000
				send(map[string]any{"type": "transcription.segment", "segment_id": 0, "text": fmt.Sprintf("partial %d", samples/1600), "is_final": false})
			}
		case "input_audio_buffer.commit":
			send(map[string]any{"type": "transcription.segment", "segment_id": 0, "text": "live final", "is_final": true})
		case "transcription.done":
			send(map[string]any{"type": "transcription.completed", "text": "live final"})
			return
		}
	}
}

// pcmRMS is the level of PCM16 (0–1).
func pcmRMS(pcm []byte) float64 {
	n := len(pcm) / 2
	if n == 0 {
		return 0
	}
	var sum float64
	for i := range n {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i*2:]))) / 32768
		sum += v * v
	}
	return math.Sqrt(sum / float64(n))
}

// timestamps finds the 512-sample chunks over speechRMS, joined into
// ranges.
func timestamps(o Opts, w http.ResponseWriter, r *http.Request) {
	if o.Mode == ModeVADError {
		http.Error(w, `{"detail":"Voice activity detection failed."}`, http.StatusInternalServerError)
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		http.Error(w, `{"detail":"bad form"}`, http.StatusBadRequest)
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, `{"detail":"file is required"}`, http.StatusBadRequest)
		return
	}
	b, _ := io.ReadAll(f)
	pcm := b[min(44, len(b)):]
	fields := map[string]string{}
	for k, v := range r.MultipartForm.Value {
		fields[k] = v[0]
	}
	record(o, Record{Event: "vad-timestamps", Fields: fields, Samples: len(pcm) / 2})
	type ts struct {
		Start int `json:"start"`
		End   int `json:"end"`
	}
	out := []ts{}
	for i := 0; (i+1)*1024 <= len(pcm); i++ {
		if pcmRMS(pcm[i*1024:(i+1)*1024]) < speechRMS {
			continue
		}
		if n := len(out); n > 0 && out[n-1].End == i*512 {
			out[n-1].End = (i + 1) * 512
		} else {
			out = append(out, ts{i * 512, (i + 1) * 512})
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"sample_rate": 16000, "timestamps": out})
}

// vadStream answers each binary message of float32 samples with a
// probability: 0.9 when its last 512 samples are loud, else 0.05.
func vadStream(o Opts, w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	total := 0
	defer func() { record(o, Record{Event: "vad-stream", Samples: total}) }()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		if o.Mode == ModeVADError && total > 8000 {
			return // the stream breaks after half a second
		}
		n := len(b) / 4
		total += n
		var sum float64
		k := min(n, 512)
		for i := n - k; i < n; i++ {
			v := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:])))
			sum += v * v
		}
		p := 0.05
		if k > 0 && math.Sqrt(sum/float64(k)) >= speechRMS {
			p = 0.9
		}
		_ = c.Write(ctx, websocket.MessageText, []byte(fmt.Sprintf(`{"probability":%g}`, p)))
	}
}
