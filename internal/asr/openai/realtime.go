package openai

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/hehehai/VoxtMini/internal/asr"
)

// settleGrace is how long Finish waits after the last known item completes
// before finalizing, so an in-flight server VAD commit cannot cut off a
// final-word commit arriving right behind it.
const defaultSettleGrace = 150 * time.Millisecond

// RealtimeClient streams audio to an OpenAI Realtime transcription
// WebSocket endpoint (wss://api.openai.com/v1/realtime?intent=transcription
// or a compatible custom/local gateway). Goroutine-safe.
type RealtimeClient struct {
	endpoint      string
	model         string
	key           string
	prompt        string
	http          *http.Client
	finishTimeout time.Duration
	settleGrace   time.Duration
}

var _ asr.Streamer = (*RealtimeClient)(nil)

// NewRealtime checks cfg and returns a Realtime WebSocket streamer.
// The endpoint must be wss (or ws to loopback / a private network);
// https/http endpoints with /realtime are converted to wss/ws. An API
// key is required for wss endpoints and optional for plain ws local
// gateways.
func NewRealtime(cfg asr.Config) (*RealtimeClient, error) {
	ep := RealtimeEndpoint(cfg.Endpoint)
	u, err := asr.CheckEndpoint(ID, ep, "wss")
	if err != nil {
		return nil, err
	}
	key := strings.TrimSpace(cfg.Key)
	if key == "" && u.Scheme != "ws" {
		return nil, asr.Errorf(ID, asr.KindConfig, "no API key")
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = DefaultModel
	}
	client := cfg.HTTPClient
	if client == nil {
		client = asr.WSClient(cfg.Proxy)
	}
	return &RealtimeClient{
		endpoint:      ep,
		model:         model,
		key:           key,
		prompt:        strings.TrimSpace(cfg.Prompt),
		http:          client,
		finishTimeout: asr.FinalTimeout,
		settleGrace:   defaultSettleGrace,
	}, nil
}

// Caps reports a streamer that takes a prompt (dictionary hints fold
// into it).
func (c *RealtimeClient) Caps() asr.Caps {
	return asr.Caps{Stream: true, Prompt: true}
}

// Model is the transcription model the client asks for.
func (c *RealtimeClient) Model() string { return c.model }

// Endpoint is the normalised WebSocket URL the client connects to.
func (c *RealtimeClient) Endpoint() string { return c.endpoint }

// Open dials the WebSocket, sends transcription_session.update, and
// returns once the server confirms the session is ready.
func (c *RealtimeClient) Open(ctx context.Context, req asr.StreamRequest) (asr.Stream, error) {
	if req.SampleRate <= 0 {
		req.SampleRate = asr.SampleRate
	}
	h := http.Header{}
	if c.key != "" {
		h.Set("Authorization", "Bearer "+c.key)
	}
	h.Set("OpenAI-Beta", "realtime=v1")
	h.Set("User-Agent", "VoxtMini")

	conn, _, err := asr.Dial(ctx, ID, c.endpoint, asr.WSOptions{Client: c.http, Header: h})
	if err != nil {
		return nil, err
	}
	ft := c.finishTimeout
	if ft <= 0 {
		ft = asr.FinalTimeout
	}
	sg := c.settleGrace
	if sg <= 0 {
		sg = defaultSettleGrace
	}
	s := &rtStream{
		WSStream:      asr.NewWSStream(ctx, conn, ID, c.model, req.SampleRate, req.SampleRate*2/10), // 100 ms of input PCM
		finishTimeout: ft,
		settleGrace:   sg,
		resamp:        newResampler(req.SampleRate, realtimeSampleRate),
	}
	prompt := Prompt(cmp.Or(strings.TrimSpace(req.Prompt), c.prompt), req.Hints)
	if err := s.Start(s.read, s.audio, "the service did not start the session in time", sessionUpdateMessage(c.model, req.Lang, prompt)); err != nil {
		return nil, err
	}
	return s, nil
}

type rtStream struct {
	*asr.WSStream
	finishTimeout time.Duration
	settleGrace   time.Duration
	text          rtTranscript
	resamp        *resampler // Send's goroutine only
	committed     atomic.Bool
	noAudio       atomic.Bool
	settled       atomic.Bool
	timedOut      atomic.Bool
}

var _ asr.Salvager = (*rtStream)(nil)

func (s *rtStream) read() {
	commitAck := false
	commitEmpty := false
	for {
		typ, data, err := s.Conn.Read(s.Ctx)
		if err != nil {
			if s.Started && s.Ctx.Err() == nil {
				if s.noAudio.Load() || s.settled.Load() {
					s.Final(s.text.String(), "")
					return
				}
				if s.timedOut.Load() {
					s.Fail(&asr.Error{Kind: asr.KindNetwork, Provider: ID, Detail: "no final result in time", Retryable: true, Err: err})
					return
				}
				if s.committed.Load() {
					st := websocket.CloseStatus(err)
					if st == websocket.StatusNormalClosure || st == websocket.StatusGoingAway {
						s.Final(s.text.String(), "")
						return
					}
				}
			}
			s.Fail(asr.WSError(s.Ctx, ID, err))
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		var ev rtServerEvent
		if json.Unmarshal(data, &ev) != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(ev.Type)) {
		case "transcription_session.updated", "session.updated":
			s.Ready()
		case "input_audio_buffer.committed":
			s.StopQuiet()
			s.text.register(ev.ItemID, ev.PreviousItemID)
			if s.committed.Load() {
				commitAck = true
			}
		case "conversation.item.created":
			s.StopQuiet()
			id := ev.ItemID
			if id == "" && ev.Item != nil {
				id = ev.Item.ID
			}
			s.text.register(id, ev.PreviousItemID)
		case "conversation.item.input_audio_transcription.delta":
			s.StopQuiet()
			s.text.addDelta(ev.ItemID, ev.Delta)
			if !s.Partial(s.text.String()) {
				return
			}
		case "conversation.item.input_audio_transcription.completed":
			wasKnown := s.text.known(ev.ItemID)
			s.text.complete(ev.ItemID, ev.Transcript)
			if !s.Partial(s.text.String()) {
				return
			}
			if s.committed.Load() {
				if !wasKnown {
					commitAck = true
				}
				if !s.text.hasPending() {
					if commitEmpty {
						s.Final(s.text.String(), "")
						return
					}
					if commitAck {
						s.armSettle()
					}
				}
			}
		case "conversation.item.input_audio_transcription.failed":
			code, msg := asr.ErrorBody(data)
			if asr.NoSpeech(code, msg) {
				s.text.complete(ev.ItemID, "")
				if s.committed.Load() && !s.text.hasPending() {
					if commitEmpty {
						s.Final(s.text.String(), "")
						return
					}
					if commitAck {
						s.armSettle()
					}
				}
				continue
			}
			s.Fail(realtimeError(code, msg, true))
			go s.Conn.Close(websocket.StatusNormalClosure, "")
			return
		case "error":
			code, msg := asr.ErrorBody(data)
			if s.Started && s.committed.Load() && (isCommitEmptyError(code, msg) || asr.NoSpeech(code, msg)) {
				commitAck = true
				commitEmpty = true
				if !s.text.hasPending() {
					s.Final(s.text.String(), "")
					return
				}
				continue
			}
			s.Fail(realtimeError(code, msg, false))
			go s.Conn.Close(websocket.StatusNormalClosure, "")
			return
		}
	}
}

// audio resamples to 24 kHz PCM16LE for input_audio_buffer.append.
func (s *rtStream) audio(frame []byte) (websocket.MessageType, []byte) {
	out := s.resamp.process(frame)
	if len(out) == 0 {
		return websocket.MessageText, nil
	}
	return websocket.MessageText, audioAppendMessage(out)
}

// Finish flushes any remaining buffered audio, sends
// input_audio_buffer.commit, and waits up to finishTimeout for pending
// transcriptions to complete.
func (s *rtStream) Finish() error {
	if ok, err := s.BeginFinish(); !ok {
		return err
	}
	if !s.SentAudio() {
		s.noAudio.Store(true)
		s.Conn.CloseNow()
		return nil
	}
	s.committed.Store(true)
	if err := s.WriteText(audioCommitMessage()); err != nil {
		return err
	}
	s.SetLimit(s.finishTimeout, func() {
		s.timedOut.Store(true)
		s.Conn.CloseNow()
	})
	return nil
}

func (s *rtStream) armSettle() {
	s.ArmQuiet(s.settleGrace, func() {
		s.settled.Store(true)
		s.Conn.CloseNow()
	})
}

// Salvage returns the text accumulated so far.
func (s *rtStream) Salvage() string { return s.text.String() }
