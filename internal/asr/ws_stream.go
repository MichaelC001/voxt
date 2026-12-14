package asr

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// WSStream is the common session of the text-event WebSocket protocols
// (Aliyun, Gemini Live and OpenAI Realtime). The provider reads its own
// events, encodes audio frames and decides how and when to finish.
type WSStream struct {
	Ctx      context.Context
	Conn     *websocket.Conn
	Rate     int
	provider string
	model    string

	startc     chan error
	events     chan Event
	done       chan struct{} // closed by Close
	readerDone chan struct{}
	closeOnce  sync.Once
	Started    bool // only the reader, as for last
	last       string

	chunk      Rechunk // Send and Finish share one goroutine
	audio      func([]byte) (websocket.MessageType, []byte)
	sent       atomic.Int64
	Finishing  atomic.Bool
	finishedAt atomic.Int64 // Unix nanoseconds of Finish

	timerMu sync.Mutex
	stopped bool
	limit   *time.Timer // hard deadline after Finish
	quiet   *time.Timer // optional, reset as messages arrive
}

func NewWSStream(ctx context.Context, conn *websocket.Conn, provider, model string, rate, frameBytes int) *WSStream {
	return &WSStream{
		Ctx: ctx, Conn: conn, provider: provider, model: model, Rate: rate,
		startc: make(chan error, 1), events: make(chan Event, 32),
		done: make(chan struct{}), readerDone: make(chan struct{}),
		chunk: Rechunk{Size: frameBytes},
	}
}

// Start runs read as the sole event sender, writes the setup messages
// and waits for the reader's verdict. On failure it closes the stream.
func (s *WSStream) Start(read func(), audio func([]byte) (websocket.MessageType, []byte), timeoutDetail string, setup ...[]byte) error {
	s.audio = audio
	go func() {
		defer close(s.readerDone)
		defer close(s.events)
		defer s.stopTimers()
		read()
	}()
	err := s.WriteText(setup...)
	if err == nil {
		select {
		case err = <-s.startc:
		case <-time.After(ConnectTimeout):
			err = &Error{Kind: KindNetwork, Provider: s.provider, Detail: timeoutDetail, Retryable: true}
		case <-s.Ctx.Done():
			err = NetError(s.Ctx, s.provider, s.Ctx.Err())
		}
	}
	if err != nil {
		s.Close()
	}
	return err
}

// Ready, Fail, Partial and Final are called only by the reader.
func (s *WSStream) Ready() {
	if !s.Started {
		s.Started = true
		s.startc <- nil
	}
}

func (s *WSStream) Fail(err error) {
	s.stopTimers()
	if !s.Started {
		s.startc <- err
		return
	}
	s.emit(Event{Kind: EventError, Err: err})
}

func (s *WSStream) Partial(text string) bool {
	if !s.Started || text == s.last {
		return true
	}
	s.last = text
	return s.emit(Event{Kind: EventPartial, Text: text})
}

func (s *WSStream) Final(text, lang string) {
	s.stopTimers()
	r := Result{Text: text, Lang: lang, Model: s.model, Duration: time.Duration(s.sent.Load()/2) * time.Second / time.Duration(s.Rate)}
	if at := s.finishedAt.Load(); at != 0 {
		r.Latency = time.Since(time.Unix(0, at))
	}
	s.emit(Event{Kind: EventFinal, Text: text, Result: r})
	go s.Conn.Close(websocket.StatusNormalClosure, "")
}

// emit sends ev unless the stream was closed; it reports whether it did.
func (s *WSStream) emit(ev Event) bool {
	select {
	case <-s.done:
		return false
	default:
	}
	select {
	case s.events <- ev:
		return true
	case <-s.done:
		return false
	}
}

func (s *WSStream) WriteText(messages ...[]byte) error {
	for _, m := range messages {
		if err := s.Conn.Write(s.Ctx, websocket.MessageText, m); err != nil {
			return WSError(s.Ctx, s.provider, err)
		}
	}
	return nil
}

// Send frames the audio as the protocol wants and sends full frames.
func (s *WSStream) Send(pcm []byte) error {
	if s.Finishing.Load() {
		return Errorf(s.provider, KindProtocol, "send after finish")
	}
	if err := s.closed(); err != nil {
		return err
	}
	// A helper frame usually matches the protocol. Writes are synchronous,
	// so in that case we can use the caller's PCM directly.
	if len(s.chunk.buf) == 0 && len(pcm) == s.chunk.Size && len(pcm) > 0 {
		return s.write(pcm)
	}
	for _, f := range s.chunk.Add(pcm) {
		if err := s.write(f); err != nil {
			return err
		}
	}
	return nil
}

func (s *WSStream) write(frame []byte) error {
	typ, msg := s.audio(frame)
	if msg == nil { // the resampler has no output yet
		return nil
	}
	if err := s.Conn.Write(s.Ctx, typ, msg); err != nil {
		return WSError(s.Ctx, s.provider, err)
	}
	s.sent.Add(int64(len(frame)))
	return nil
}

// BeginFinish flushes any remaining audio and reports whether the
// provider should send its end message (false on a repeated Finish).
func (s *WSStream) BeginFinish() (bool, error) {
	if !s.Finishing.CompareAndSwap(false, true) {
		return false, nil
	}
	if err := s.closed(); err != nil {
		return false, err
	}
	if rest := s.chunk.Rest(); len(rest) > 0 {
		if err := s.write(rest); err != nil {
			return false, err
		}
	}
	s.finishedAt.Store(time.Now().UnixNano())
	return true, nil
}

func (s *WSStream) SentAudio() bool { return s.sent.Load() > 0 }

// SetLimit and ArmQuiet cannot start timers after the reader has ended,
// even when the service answers before Finish returns from WriteText.
func (s *WSStream) SetLimit(d time.Duration, f func()) {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()
	if !s.stopped {
		s.limit = time.AfterFunc(d, f)
	}
}

func (s *WSStream) ArmQuiet(d time.Duration, f func()) {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()
	if s.quiet != nil {
		s.quiet.Reset(d)
	} else if !s.stopped {
		s.quiet = time.AfterFunc(d, f)
	}
}

func (s *WSStream) StopQuiet() {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()
	s.stopQuietLocked()
}

func (s *WSStream) stopQuietLocked() {
	if s.quiet != nil {
		s.quiet.Stop()
		s.quiet = nil
	}
}

func (s *WSStream) stopTimers() {
	s.timerMu.Lock()
	defer s.timerMu.Unlock()
	s.stopped = true
	if s.limit != nil {
		s.limit.Stop()
	}
	s.stopQuietLocked()
}

func (s *WSStream) closed() error {
	select {
	case <-s.done:
		return Errorf(s.provider, KindCancelled, "the stream is closed")
	default:
		return nil
	}
}

// Close abandons the stream and waits for Events to close.
func (s *WSStream) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		s.stopTimers()
		s.Conn.CloseNow()
	})
	<-s.readerDone
}

func (s *WSStream) Events() <-chan Event { return s.events }
