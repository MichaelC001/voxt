package gemini

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/hehehai/VoxtMini/internal/asr"
)

// drainQuiet ends the wait for the final text once the service has said
// nothing for this long after audioStreamEnd: the live API documents no
// session-end event, and a pause in speech ends a turn anyway (Voxt waits
// 2.5 s after audioStreamEnd). A test shortens it.
var drainQuiet = 2500 * time.Millisecond

// transcript is the text so far: the settled segments and the draft of
// the current one. Goroutine-safe (Salvage reads it).
type transcript struct {
	mu        sync.Mutex
	committed []string
	interim   string
}

func (t *transcript) commit(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := len(t.committed); s != "" && (n == 0 || t.committed[n-1] != s) {
		t.committed = append(t.committed, s)
	}
	t.interim = ""
}

func (t *transcript) setInterim(s string) {
	t.mu.Lock()
	t.interim = s
	t.mu.Unlock()
}

// String is the committed segments and the draft, joined.
func (t *transcript) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return join(append(append([]string(nil), t.committed...), t.interim))
}

// stream is an open session. The reader goroutine is the only sender on
// events.
type stream struct {
	*asr.WSStream
	text    transcript
	ended   atomic.Bool // audioStreamEnd went out
	drained atomic.Bool // the drain ended the wait: final with the text so far
}

func open(ctx context.Context, c *Client, req asr.StreamRequest) (*stream, error) {
	conn, _, err := asr.Dial(ctx, ID, c.connectURL(), asr.WSOptions{Client: c.http})
	if err != nil {
		return nil, redact(err, c.key)
	}
	s := &stream{WSStream: asr.NewWSStream(ctx, conn, ID, c.model, req.SampleRate, req.SampleRate*2/10)} // 100 ms
	audio := func(frame []byte) (websocket.MessageType, []byte) {
		return websocket.MessageText, audioMessage(frame, s.Rate)
	}
	if err := s.Start(s.read, audio, "the service did not complete the setup in time", setupMessage(c.model, req)); err != nil {
		return nil, err
	}
	return s, nil
}

// read reads the service's messages until the end: it answers the setup
// with Ready or Fail, then sends partials and the one final or error on events.
func (s *stream) read() {
	for {
		typ, data, err := s.Conn.Read(s.Ctx)
		if err != nil {
			if s.Started && s.Ctx.Err() == nil && (s.drained.Load() || s.ended.Load() && s.normalEnd(err)) {
				s.Final(s.text.String(), "")
				return
			}
			s.Fail(readError(s.Ctx, err))
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		m, ok := parse(data)
		if !ok {
			continue
		}
		if m.err != nil {
			s.Fail(m.err)
			go s.Conn.Close(websocket.StatusNormalClosure, "")
			return
		}
		if m.setupComplete && !s.Started {
			s.Ready()
			continue
		}
		if !s.Started {
			continue
		}
		if m.final != "" {
			s.text.commit(m.final)
		} else if m.interim != "" {
			s.text.setInterim(m.interim)
		}
		if !s.Partial(s.text.String()) {
			return
		}
		// A turn ends on every pause: only a terminal event after our
		// own audioStreamEnd ends the session.
		if s.ended.Load() {
			if m.turnComplete || m.goAway {
				s.Final(s.text.String(), "")
				return
			}
			s.ArmQuiet(drainQuiet, s.drain)
		}
	}
}

// normalEnd: after audioStreamEnd, the socket's end is the session's
// end (Google closes it once the stream is over) when the text is in or
// the close was a normal one.
func (s *stream) normalEnd(err error) bool {
	if s.text.String() != "" {
		return true
	}
	st := websocket.CloseStatus(err)
	return st == websocket.StatusNormalClosure || st == websocket.StatusGoingAway
}

// readError classifies a read error; a close frame's reason corrects the
// kind (Google closes with 1007/1008 and the reason for a bad key or an
// unknown model).
func readError(ctx context.Context, err error) *asr.Error {
	e := asr.WSError(ctx, ID, err)
	var ce websocket.CloseError
	if ctx.Err() == nil && errors.As(err, &ce) && ce.Reason != "" &&
		ce.Code != websocket.StatusNormalClosure && ce.Code != websocket.StatusGoingAway {
		reclassify(e, ce.Reason)
	}
	return e
}

// Finish sends what is left of the audio and audioStreamEnd, then waits
// for a terminal event, the socket's end, drainQuiet of silence or at
// most asr.FinalTimeout: the final text is the text so far then.
func (s *stream) Finish() error {
	if ok, err := s.BeginFinish(); !ok {
		return err
	}
	if err := s.WriteText(endMessage()); err != nil {
		return err
	}
	s.ended.Store(true)
	s.ArmQuiet(drainQuiet, s.drain)
	s.SetLimit(asr.FinalTimeout, s.drain)
	return nil
}

// drain ends the wait: the reader sees the closed socket and sends the
// final text.
func (s *stream) drain() {
	s.drained.Store(true)
	s.Conn.CloseNow()
}

// Salvage is the text so far.
func (s *stream) Salvage() string { return s.text.String() }

var _ asr.Salvager = (*stream)(nil)

// redact removes the key from a handshake's error: a failed dial's error
// names the URL, query included.
func redact(err error, key string) error {
	var e *asr.Error
	if !errors.As(err, &e) {
		return &redacted{msg: scrub(err.Error(), key), err: err}
	}
	x := *e
	x.Detail = scrub(x.Detail, key)
	if x.Err != nil {
		x.Err = &redacted{msg: scrub(x.Err.Error(), key), err: x.Err}
	}
	return &x
}

func scrub(s, key string) string {
	for _, k := range []string{key, url.QueryEscape(key)} {
		if k != "" {
			s = strings.ReplaceAll(s, k, "REDACTED")
		}
	}
	return s
}

// redacted is an error with its message scrubbed of the key. It does not
// unwrap: the cause's message has the key (the *asr.Error's Kind is the
// classification callers use).
type redacted struct {
	msg string
	err error
}

func (r *redacted) Error() string { return r.msg }
