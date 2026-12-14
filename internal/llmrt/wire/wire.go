// Package wire is the wire format between VoxtMini and voxtmini-llm, the
// Swift process that runs the language models: the helper protocol's
// envelope (JSON objects, one per line, over the process's stdin and
// stdout) with methods of its own. The spec is docs/llm-protocol.md;
// llm/Fixtures/*.jsonl are golden transcripts that this package's tests
// and the Swift package's (llm/Tests) both decode. The Swift mirror of
// these types is llm/Sources/VoxtMiniLLMKit/Wire*.swift.
//
// This package has no behaviour beyond encoding:
// internal/llmrt owns the process.
package wire

import (
	"errors"

	"github.com/hehehai/VoxtMini/internal/envelope"
)

// Version is the protocol this app speaks, sent in llm.hello.
const Version = 1

const MaxLine = envelope.MaxLine

// Message is one request, notification or response on the wire.
type Message envelope.Message[Error]
type Kind = envelope.Kind

const (
	KindInvalid      = envelope.KindInvalid
	KindRequest      = envelope.KindRequest
	KindNotification = envelope.KindNotification
	KindResponse     = envelope.KindResponse
)

func (m *Message) Kind() Kind               { return (*envelope.Message[Error])(m).Kind() }
func (m *Message) DecodeParams(v any) error { return envelope.DecodeRaw(m.Params, v) }
func (m *Message) DecodeResult(v any) error { return envelope.DecodeRaw(m.Result, v) }

func Decode(line []byte) (Message, error) {
	var m Message
	if err := envelope.Decode("wire", line, &m); err != nil {
		return Message{}, err
	}
	return m, nil
}

func Encode(m Message) ([]byte, error) { return envelope.Encode(m) }

func NewRequest(id, method string, params any) (Message, error) {
	raw, err := envelope.Marshal(params)
	return Message{ID: id, Method: method, Params: raw}, err
}

func NewNotification(method string, params any) (Message, error) {
	return NewRequest("", method, params)
}

func NewResult(id string, result any) (Message, error) {
	raw, err := envelope.Result(result)
	return Message{ID: id, Result: raw}, err
}

func NewError(id string, e *Error) Message { return Message{ID: id, Error: e} }

type Error envelope.Error

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Is lets errors.Is(err, &wire.Error{Code: wire.CodeCancelled}) match by code.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.Code == e.Code && t.Message == ""
}

// Error codes. The process may only send these; the app treats an unknown
// code as CodeInternal.
const (
	CodeBadRequest       = "bad_request"
	CodeMethodNotFound   = "method_not_found"
	CodeNotInitialized   = "not_initialized"
	CodeProtocolMismatch = "protocol_mismatch" // data: {"supported":[1]}
	CodeCancelled        = "cancelled"
	CodeLoadFailed       = "load_failed"
	CodeContextLength    = "context_length"
	CodeInternal         = "internal"
)

// Codes lists every error code the process may send.
var Codes = []string{
	CodeBadRequest, CodeMethodNotFound, CodeNotInitialized, CodeProtocolMismatch,
	CodeCancelled, CodeLoadFailed, CodeContextLength, CodeInternal,
}
