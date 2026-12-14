// Package openai is the OpenAI-compatible file transcriber: one
// multipart upload to …/audio/transcriptions after the recording stops.
// OpenAI itself, and anything that speaks its API (Groq, SiliconFlow,
// MOSS…) with a custom endpoint and model. The ASR prompt goes in the
// "prompt" field, with the dictionary's terms folded into it.
package openai

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// ID is the provider's preset id.
const ID = "openai"

// DefaultEndpoint and DefaultModel are OpenAI's.
const (
	DefaultEndpoint = "https://api.openai.com/v1/audio/transcriptions"
	DefaultModel    = "gpt-4o-mini-transcribe"
)

// Models are the models offered in the model menu (any id may be typed).
var Models = []string{"gpt-4o-mini-transcribe", "gpt-4o-transcribe", "whisper-1"}

// MaxBytes is OpenAI's upload limit (25 MB).
const MaxBytes = 25 << 20

// maxPrompt bounds the prompt: Whisper reads its last 224 tokens only.
const maxPrompt = 800

// Client is a configured transcriber. Goroutine-safe.
type Client struct {
	transport *asr.FileTransport
	model     string
	prompt    string
	// Sleep waits before a retry (tests replace it).
	Sleep func(time.Duration)
}

var _ asr.FileTranscriber = (*Client)(nil)

// New checks cfg and returns a client. The endpoint may be the full
// transcription URL or an API root ending in /v1 (…/audio/transcriptions
// is added); it must be https (http only on loopback).
func New(cfg asr.Config) (*Client, error) {
	model := cmp.Or(strings.TrimSpace(cfg.Model), DefaultModel)
	transport, err := cfg.FileTransport(ID, Endpoint(cfg.Endpoint))
	if err != nil {
		return nil, err
	}
	return &Client{transport: transport, model: model, prompt: strings.TrimSpace(cfg.Prompt), Sleep: time.Sleep}, nil
}

// Endpoint is the transcription URL for what the user typed: "" is
// DefaultEndpoint, and an API root (…/v1, a path without /audio/) gets
// /audio/transcriptions appended.
func Endpoint(raw string) string {
	ep := strings.TrimSpace(raw)
	if ep == "" {
		return DefaultEndpoint
	}
	base, query, _ := strings.Cut(ep, "?")
	base = strings.TrimRight(base, "/")
	if !strings.Contains(base, "/audio/") {
		base += "/audio/transcriptions"
	}
	if query != "" {
		return base + "?" + query
	}
	return base
}

// Caps: an upload of at most 25 MB with a prompt; hints go into it.
func (c *Client) Caps() asr.Caps {
	return asr.Caps{File: true, Prompt: true, MaxBytes: MaxBytes}
}

// Model is the model the client asks for.
func (c *Client) Model() string { return c.model }

// Transcribe uploads req's audio. Network failures, 5xx and rate limits
// are retried once.
func (c *Client) Transcribe(ctx context.Context, req asr.FileRequest) (asr.Result, error) {
	if size := req.FileSize(); size > MaxBytes {
		return asr.Result{}, asr.Errorf(ID, asr.KindAudio, "the recording is %d MB, over the 25 MB limit", size>>20)
	}
	name := "audio.wav"
	if req.Format != "" && req.Format != "pcm" {
		name = "audio." + req.Format
	}
	// File first, then model, response_format, language and prompt.
	fields := [][2]string{{"model", c.model}, {"response_format", "json"}}
	if lang := isoLanguage(req.Lang); lang != "" {
		fields = append(fields, [2]string{"language", lang})
	}
	p := Prompt(cmp.Or(strings.TrimSpace(req.Prompt), c.prompt), req.Hints)
	if p != "" && !strings.Contains(c.model, "diarize") {
		fields = append(fields, [2]string{"prompt", p})
	}
	body, ctype := req.Multipart(name, mimeType(name), nil, fields)
	start := time.Now()
	res, err := c.post(ctx, body, ctype)
	if e, ok := err.(*asr.Error); ok && e.Retryable && ctx.Err() == nil {
		c.Sleep(700 * time.Millisecond)
		res, err = c.post(ctx, body, ctype)
	}
	if err != nil {
		return asr.Result{}, err
	}
	res.Model = c.model
	res.Latency = time.Since(start)
	return res, nil
}

func (c *Client) post(ctx context.Context, body []byte, ctype string) (asr.Result, error) {
	ctx, cancel := asr.FileContext(ctx)
	defer cancel()
	resp, err := c.transport.Post(ctx, body, map[string]string{
		"Content-Type":  ctype,
		"Accept":        "application/json, text/plain",
		"Authorization": "Bearer " + c.transport.Key,
	})
	if err != nil {
		return asr.Result{}, err
	}
	if resp.StatusCode/100 != 2 {
		code, msg := resp.ErrorBody()
		if resp.StatusCode/100 == 4 && asr.NoSpeech(code, msg) {
			return asr.Result{}, nil // silence: nothing was said (StepFun's 400 "no speech found")
		}
		return asr.Result{}, asr.HTTPError(ID, resp.StatusCode, code, msg)
	}
	return parse(resp.Body)
}

// parse reads {"text": …} (with "language" and "duration" in the
// verbose format), or a plain text answer.
func parse(raw []byte) (asr.Result, error) {
	s := strings.TrimSpace(string(raw))
	if strings.HasPrefix(s, "{") {
		var v struct {
			Text     *string `json:"text"`
			Language string  `json:"language"`
			Duration float64 `json:"duration"`
			Segments []struct {
				Text string `json:"text"`
			} `json:"segments"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return asr.Result{}, &asr.Error{Kind: asr.KindProtocol, Provider: ID, Detail: asr.Clip(s, 200), Err: err}
		}
		if len(v.Error) > 0 && string(v.Error) != "null" {
			code, msg := asr.ErrorBody(raw)
			return asr.Result{}, asr.HTTPError(ID, 500, code, msg)
		}
		text := ""
		switch {
		case v.Text != nil && strings.TrimSpace(*v.Text) != "" || v.Text != nil && len(v.Segments) == 0:
			text = *v.Text
		case len(v.Segments) > 0:
			var parts []string
			for _, sg := range v.Segments {
				parts = append(parts, strings.TrimSpace(sg.Text))
			}
			text = strings.Join(parts, " ")
		default:
			return asr.Result{}, &asr.Error{Kind: asr.KindProtocol, Provider: ID, Detail: "the answer has no text: " + asr.Clip(s, 200)}
		}
		return asr.Result{Text: strings.TrimSpace(text), Lang: v.Language, Duration: time.Duration(v.Duration * float64(time.Second))}, nil
	}
	return asr.Result{Text: s}, nil
}

// Prompt is the "prompt" field: the user's prompt, then the hints as a
// comma-separated list of terms (Whisper follows the spelling of what it
// was prompted with), at most 800 bytes, keeping the start.
func Prompt(prompt string, hints []string) string {
	prompt = strings.TrimSpace(prompt)
	var terms []string
	for _, h := range hints {
		if h = strings.TrimSpace(h); h != "" {
			terms = append(terms, h)
		}
	}
	if len(terms) > 0 {
		list := strings.Join(terms, ", ")
		if prompt == "" {
			prompt = list
		} else {
			prompt += "\n" + list
		}
	}
	if len(prompt) > maxPrompt {
		cut := maxPrompt
		for cut > 0 && prompt[cut]&0xC0 == 0x80 {
			cut--
		}
		prompt = prompt[:cut]
	}
	return prompt
}

// isoLanguage is the ISO-639-1 code OpenAI wants: "zh-Hans" → "zh".
func isoLanguage(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexAny(lang, "-_"); i > 0 {
		lang = lang[:i]
	}
	if len(lang) != 2 {
		return ""
	}
	return lang
}

func mimeType(name string) string {
	switch {
	case strings.HasSuffix(name, ".wav"):
		return "audio/wav"
	case strings.HasSuffix(name, ".m4a"):
		return "audio/mp4"
	case strings.HasSuffix(name, ".mp3"):
		return "audio/mpeg"
	}
	return "application/octet-stream"
}
