// Package types holds Gateway-specific data structures.
package types

import "errors"

// Standard error codes used by Gateway handlers.
// These map to pkg/errors.AppError codes for consistency.
var (
	ErrMissingAuth       = errors.New("authorization header required")
	ErrInvalidAuthFormat = errors.New("invalid authorization format")
	ErrMissingModel      = errors.New("model field is required")
	ErrMissingMessages   = errors.New("messages field is required")
	ErrEmptyMessages     = errors.New("messages must contain at least one message")
	ErrInvalidRole       = errors.New("message role must be one of: system, developer, user, assistant, tool")
)

// ValidMessageRoles lists the accepted values for message.role.
var ValidMessageRoles = map[string]bool{
	"system":    true,
	"developer": true,
	"user":      true,
	"assistant": true,
	"tool":      true,
}

// SSE event types emitted during streaming.
const (
	SSEEventMessage  = "" // default / message chunk (no explicit event type)
	SSEEventError    = "error"
	SSEEventDone     = "done"
	SSEEventWarnings = "warnings"
	SSEDataDone      = "[DONE]"
)
