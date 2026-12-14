package mcp

// Content-free audit log for MCP calls and refused connections.
// Records never include user text, audio content, prompts, or API keys.

import (
	"context"
	"time"
)

// Refused is the audit Result for a connection VoxtMini declined.
const Refused = "refused"

// CallRecord is one audited MCP call or refused connection.
type CallRecord struct {
	At         time.Time `json:"at"`
	ClientKey  string    `json:"clientKey"`
	ClientName string    `json:"clientName"`
	Tool       string    `json:"tool"`
	Scope      string    `json:"scope"`
	Count      int       `json:"count,omitempty"`
	Result     string    `json:"result"` // "ok", "refused", or error code
	DurationMS int64     `json:"durationMs"`
	Bytes      int       `json:"bytes"`
}

// Audit records MCP calls. Implementations must never persist user text,
// audio, prompts, or credentials.
type Audit interface {
	Record(ctx context.Context, rec CallRecord)
}
