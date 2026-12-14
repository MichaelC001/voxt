// Package mimo is Xiaomi MiMo's speech recognition: a recording sent as
// an OpenAI-style chat completion whose user message is the audio
// (input_audio, a base64 data URI), with asr_options.language; the text
// is the answer's message. Ported from Voxt (RemoteASRFileRequests
// transcribeXiaomiMiMo, RemoteASRTextSupport.xiaomiMiMoASRPayload).
//
// Imports: asr.
package mimo

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// ID is the service's preset id.
const ID = "mimo"

// DefaultEndpoint and DefaultModel are Xiaomi's.
const (
	DefaultEndpoint = "https://api.xiaomimimo.com/v1/chat/completions"
	DefaultModel    = "mimo-v2.5-asr"
)

// Models are the suggested models.
var Models = []string{DefaultModel}

// MaxBytes bounds a recording (as a data URI in a JSON body).
const MaxBytes = 20 << 20

// Client is a configured transcriber. Goroutine-safe.
type Client struct {
	transport *asr.FileTransport
	model     string
}

var _ asr.FileTranscriber = (*Client)(nil)

// New checks cfg and returns a client. The endpoint may be the full
// chat completions URL or an API root (…/v1).
func New(cfg asr.Config) (*Client, error) {
	model := cmp.Or(strings.TrimSpace(cfg.Model), DefaultModel)
	transport, err := cfg.FileTransport(ID, Endpoint(cfg.Endpoint))
	if err != nil {
		return nil, err
	}
	return &Client{transport: transport, model: model}, nil
}

// Endpoint is the chat completions URL for what the user typed: ""
// is DefaultEndpoint, an API root gets /chat/completions appended.
func Endpoint(raw string) string {
	ep := strings.TrimRight(strings.TrimSpace(raw), "/")
	switch {
	case ep == "":
		return DefaultEndpoint
	case strings.HasSuffix(ep, "/chat/completions"):
		return ep
	}
	return ep + "/chat/completions"
}

// Caps: one upload, no prompt or hints (the API takes none).
func (c *Client) Caps() asr.Caps { return asr.Caps{File: true, MaxBytes: MaxBytes} }

// Model is the model the client asks for.
func (c *Client) Model() string { return c.model }

// Language is the service's language option for a hint: "zh", "en",
// else "auto".
func Language(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexAny(l, "-_"); i > 0 {
		l = l[:i]
	}
	if l == "zh" || l == "en" {
		return l
	}
	return "auto"
}

func (c *Client) body(req asr.FileRequest) []byte {
	lang, _ := json.Marshal(Language(req.Lang))
	model, _ := json.Marshal(c.model)
	prefix := `{"asr_options":{"language":` + string(lang) + `},` +
		`"messages":[{"content":[{"input_audio":{"data":"data:audio/wav;base64,`
	suffix := `"},"type":"input_audio"}],"role":"user"}],"model":` + string(model) + `}`
	return req.InlineJSON(prefix, suffix)
}

// Transcribe sends req's audio.
func (c *Client) Transcribe(ctx context.Context, req asr.FileRequest) (asr.Result, error) {
	if size := req.FileSize(); size > MaxBytes {
		return asr.Result{}, asr.Errorf(ID, asr.KindAudio, "the recording is %d MB, over the 20 MB limit", size>>20)
	}
	body := c.body(req)
	ctx, cancel := asr.FileContext(ctx)
	defer cancel()
	start := time.Now()
	resp, err := c.transport.Post(ctx, body, map[string]string{
		"Content-Type":  "application/json",
		"Accept":        "application/json",
		"Authorization": "Bearer " + c.transport.Key,
	})
	if err != nil {
		return asr.Result{}, err
	}
	if resp.StatusCode/100 != 2 {
		code, msg := resp.ErrorBody()
		return asr.Result{}, asr.HTTPError(ID, resp.StatusCode, code, msg)
	}
	text, err := parse(resp.Body)
	if err != nil {
		return asr.Result{}, err
	}
	return asr.Result{Text: text, Model: c.model, Latency: time.Since(start)}, nil
}

// parse reads the chat completion's first message.
func parse(raw []byte) (string, error) {
	var v struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", &asr.Error{Kind: asr.KindProtocol, Provider: ID, Detail: asr.Clip(string(raw), 200), Err: err}
	}
	if len(v.Choices) == 0 {
		return "", &asr.Error{Kind: asr.KindProtocol, Provider: ID, Detail: "no choices: " + asr.Clip(string(raw), 200)}
	}
	c := v.Choices[0].Message.Content
	var s string
	if json.Unmarshal(c, &s) == nil {
		return strings.TrimSpace(s), nil
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(c, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
		}
		return strings.TrimSpace(b.String()), nil
	}
	return "", &asr.Error{Kind: asr.KindProtocol, Provider: ID, Detail: "unexpected content: " + asr.Clip(string(c), 200)}
}
