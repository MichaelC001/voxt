// Package envelope implements the line-delimited JSON shared by the Swift
// helper and the language model process. Each protocol defines its own
// Message and Error types so their replies (and errors.Is) stay distinct.
package envelope

import (
	"encoding/json"
	"fmt"
)

// MaxLine bounds one message on the wire, in bytes.
const MaxLine = 4 << 20

// Message is one line on the wire. Exactly one shape applies:
//
//	request       id + method (+ params)        app → process
//	notification  method (+ params), no id      process → app
//	response      id + result | id + error      process → app
type Message[E any] struct {
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *E              `json:"error,omitempty"`
}

// Kind is a message's shape.
type Kind int

const (
	KindInvalid Kind = iota
	KindRequest
	KindNotification
	KindResponse
)

func (k Kind) String() string {
	return [...]string{"invalid", "request", "notification", "response"}[k]
}

// Kind classifies m.
func (m *Message[E]) Kind() Kind {
	switch {
	case m.Method != "" && m.Result == nil && m.Error == nil:
		if m.ID != "" {
			return KindRequest
		}
		return KindNotification
	case m.Method == "" && m.ID != "" && (m.Result == nil) != (m.Error == nil):
		return KindResponse
	}
	return KindInvalid
}

// Decode validates one line. Decode into the protocol's own Message so
// encoding/json retains the original type names in unmarshal errors.
func Decode(name string, line []byte, m interface{ Kind() Kind }) error {
	if err := json.Unmarshal(line, m); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if m.Kind() == KindInvalid {
		return fmt.Errorf("%s: not a request, notification or response: %.200s", name, line)
	}
	return nil
}

// Encode returns m as one line, with its trailing newline.
func Encode(m any) ([]byte, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Marshal omits nil params; Result encodes a nil result as {} instead.
func Marshal(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

func Result(v any) (json.RawMessage, error) {
	if v == nil {
		return json.RawMessage(`{}`), nil
	}
	return json.Marshal(v)
}

func DecodeRaw(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

// Error is a response's failure.
type Error struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Payload pairs a request's params and result types in one method table.
// Only allocate the side being decoded.
func Payload[P, R any](result bool) any {
	if result {
		return new(R)
	}
	return new(P)
}
