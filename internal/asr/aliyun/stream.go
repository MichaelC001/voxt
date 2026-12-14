package aliyun

import (
	"context"
	"net/http"
	"sync/atomic"

	"github.com/coder/websocket"
	"github.com/hehehai/VoxtMini/internal/asr"
)

// protocol is one of the two wire protocols: it builds the client's
// messages and reads the server's, keeping the text. Its methods are
// pure; only handle and current keep state, and only the stream's reader
// calls them (current also after the reader is done).
type protocol interface {
	start() [][]byte                                    // text messages that open the task or session
	audio(frame []byte) (websocket.MessageType, []byte) // one frame of PCM
	finish() [][]byte                                   // text messages that end the audio
	frameSize() int
	// handle reads one text message from the service; finishing: the
	// client has sent finish(). An error is an *asr.Error that ends the
	// stream.
	handle(data []byte, finishing bool) (step, error)
	current() string  // the whole text so far
	language() string // as the service reported it, ""
}

// step is what a server message meant.
type step uint8

const (
	stepIgnore  step = iota // nothing for the caller
	stepStarted             // the task or session is accepted: audio may flow
	stepText                // the text may have changed
	stepDone                // the final text is in
)

// stream is an open task or session. The reader goroutine owns the
// protocol's state and is the only sender on events.
type stream struct {
	*asr.WSStream
	p        protocol
	timedOut atomic.Bool
}

func open(ctx context.Context, c *Client, h http.Header, p protocol, req asr.StreamRequest) (*stream, error) {
	conn, _, err := asr.Dial(ctx, ID, c.endpoint, asr.WSOptions{Client: c.http, Header: h})
	if err != nil {
		return nil, err
	}
	s := &stream{WSStream: asr.NewWSStream(ctx, conn, ID, c.model, req.SampleRate, p.frameSize()), p: p}
	if err := s.Start(s.read, p.audio, "the service did not start the session in time", p.start()...); err != nil {
		return nil, err
	}
	return s, nil
}

// read reads the service's messages until the end: it answers the start
// with Ready or Fail, then sends partials and the one final or error on events.
func (s *stream) read() {
	for {
		typ, data, err := s.Conn.Read(s.Ctx)
		if err != nil {
			s.Fail(s.readError(err))
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		st, herr := s.p.handle(data, s.Finishing.Load())
		if herr != nil {
			s.Fail(herr)
			go s.Conn.Close(websocket.StatusNormalClosure, "")
			return
		}
		switch st {
		case stepStarted:
			s.Ready()
		case stepText:
			if !s.Partial(s.p.current()) {
				return
			}
		case stepDone:
			if !s.Started {
				s.Fail(&asr.Error{Kind: asr.KindProtocol, Provider: ID, Detail: "the service ended the session before starting it"})
				return
			}
			s.Final(s.p.current(), s.p.language())
			return
		}
	}
}

func (s *stream) readError(err error) *asr.Error {
	if s.timedOut.Load() && s.Ctx.Err() == nil {
		return &asr.Error{Kind: asr.KindNetwork, Provider: ID, Detail: "no final result in time", Retryable: true, Err: err}
	}
	return asr.WSError(s.Ctx, ID, err)
}

// Finish sends what is left of the audio and the protocol's end, then
// bounds the wait for the final text by asr.FinalTimeout.
func (s *stream) Finish() error {
	if ok, err := s.BeginFinish(); !ok {
		return err
	}
	if err := s.WriteText(s.p.finish()...); err != nil {
		return err
	}
	s.SetLimit(asr.FinalTimeout, func() {
		s.timedOut.Store(true)
		s.Conn.CloseNow()
	})
	return nil
}
