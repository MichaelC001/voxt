package gemini

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// Original JSON schema and encoder, for byte comparisons and benchmarks.
type generateRequest struct {
	SystemInstruction *contentBlock  `json:"systemInstruction,omitempty"`
	Contents          []contentBlock `json:"contents"`
	GenerationConfig  fileGenConfig  `json:"generationConfig"`
}

type contentBlock struct {
	Role  string        `json:"role,omitempty"`
	Parts []contentPart `json:"parts"`
}

type contentPart struct {
	Text       string `json:"text,omitempty"`
	InlineData *blob  `json:"inlineData,omitempty"`
}

type fileGenConfig struct {
	Temperature    float64         `json:"temperature"`
	ThinkingConfig *thinkingConfig `json:"thinkingConfig,omitempty"`
}

type thinkingConfig struct {
	ThinkingBudget int `json:"thinkingBudget"`
}

func (c *FileClient) referenceBody(req asr.FileRequest, mimeType string, disableThinking bool) []byte {
	audio := req.Audio
	if req.Format == "pcm" {
		audio = asr.WAV(audio, req.SampleRate)
	}
	prompt := c.buildPrompt(req)
	cfg := fileGenConfig{Temperature: 0}
	if disableThinking {
		cfg.ThinkingConfig = &thinkingConfig{ThinkingBudget: 0}
	}
	return mustJSON(generateRequest{
		SystemInstruction: &contentBlock{
			Parts: []contentPart{{Text: fileSystemInstruction}},
		},
		Contents: []contentBlock{{
			Role: "user",
			Parts: []contentPart{
				{InlineData: &blob{
					MimeType: mimeType,
					Data:     base64.StdEncoding.EncodeToString(audio),
				}},
				{Text: prompt},
			},
		}},
		GenerationConfig: cfg,
	})
}

func TestGenerateBodyBytes(t *testing.T) {
	c := &FileClient{}
	for format, mime := range map[string]string{
		"": "audio/wav", "pcm": "audio/wav", "wav": "audio/wav",
		"mp3": "audio/mpeg", "m4a": "audio/mp4", "ogg": "audio/ogg", "flac": "audio/flac",
		"x-\"<&\n": "audio/x-\"<&\n",
	} {
		for _, size := range []int{0, 1, 2, 3, 3200} {
			req := asr.FileRequest{
				Audio: bytes.Repeat([]byte{0xfb}, size), Format: format, SampleRate: 8000,
				Lang: "zh", Others: []string{"en"}, Hints: []string{`"data":""`},
				Prompt: "\"\\\n<&> 你好\u2028\xff",
			}
			for _, disable := range []bool{true, false} {
				want := c.referenceBody(req, mime, disable)
				if got := c.generateBody(req, disable); !bytes.Equal(got, want) {
					t.Fatalf("%q %d disableThinking=%v:\n%s\nwant %s", format, size, disable, got, want)
				}
			}
		}
	}
}

func BenchmarkFileBody5Min(b *testing.B) {
	c := &FileClient{}
	req := asr.FileRequest{Audio: asr.Silence(5 * time.Minute), Format: "pcm", Lang: "en"}
	b.Run("before", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			c.referenceBody(req, "audio/wav", true)
		}
	})
	b.Run("after", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			c.generateBody(req, true)
		}
	})
}
