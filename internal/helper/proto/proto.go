// Package proto is the wire format between VoxtMini and voxtmini-helper,
// the Swift helper that records the microphone, watches the keyboard,
// reads and writes text in the app in front and reads browser URLs:
// JSON-RPC-shaped messages, one per line, over the helper's stdin (app →
// helper) and stdout (helper → app). The spec is docs/helper-protocol.md;
// helper/Fixtures/*.jsonl are golden transcripts that this package's tests
// and the Swift helper's (helper/Tests) both decode, so the two sides
// cannot drift apart silently. The Swift mirror of these types is
// helper/Sources/VoxtMiniHelperKit/Wire*.swift.
//
// It is a subset of AudioSmith's engine protocol 2, with the same
// envelope: no "jsonrpc" member, ids are strings, error codes are strings
// (see the Code* constants), and the helper never sends requests (only
// responses and notifications). Unlike the engine's, some notifications
// belong to no request: hotkey.event comes whenever the user presses a
// bound key, app.activated whenever another app comes to the front.
//
// This package has no behaviour beyond encoding: the
// supervisor (internal/helper) owns process handling.
package proto

import (
	"errors"
	"fmt"

	"github.com/hehehai/VoxtMini/internal/envelope"
)

// Version is the protocol this app speaks, sent in helper.hello.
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
	if err := envelope.Decode("proto", line, &m); err != nil {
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

// Is lets errors.Is(err, &proto.Error{Code: proto.CodeBusy}) match by code.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.Code == e.Code && t.Message == ""
}

// Errorf builds an Error with a formatted message.
func Errorf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Error codes. The helper may only send these; the app treats an unknown
// code as CodeInternal.
const (
	CodeBadRequest        = "bad_request"        // malformed params
	CodeMethodNotFound    = "method_not_found"   // unknown method
	CodeNotInitialized    = "not_initialized"    // request before helper.hello
	CodeProtocolMismatch  = "protocol_mismatch"  // hello with a protocol the helper does not speak; data: {"supported":[1]}
	CodeBusy              = "busy"               // a recording is running already
	CodeCancelled         = "cancelled"          // the job was cancelled (job.cancel or shutdown)
	CodePermissionDenied  = "permission_denied"  // macOS refused a permission; data: {"permission":"microphone"|"accessibility"}
	CodeDeviceUnavailable = "device_unavailable" // no input device works (the chosen one and the default failed); data: {"device":"…"}
	CodeUnsupported       = "unsupported"        // the helper cannot do it on this Mac; data: {"capability":"…"}
	CodeTimeout           = "timeout"            // the helper gave up waiting on macOS (an app that did not answer Accessibility)
	CodeInternal          = "internal"           // anything else; message carries the detail
	CodeContextLength     = "context_length"     // apple.chat: the prompt and answer do not fit Apple Intelligence's window
	CodeRefused           = "refused"            // apple.chat: Apple Intelligence's guardrails refused the request
)

// Codes lists every error code the helper may send.
var Codes = []string{
	CodeBadRequest, CodeMethodNotFound, CodeNotInitialized, CodeProtocolMismatch, CodeBusy, CodeCancelled,
	CodePermissionDenied, CodeDeviceUnavailable, CodeUnsupported, CodeTimeout, CodeInternal,
	CodeContextLength, CodeRefused,
}
