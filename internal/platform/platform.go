// Package platform provides infrastructure primitives used by multiple modules.
package platform

import (
	"net/http"
	"time"

	"github.com/modelflow/modelflow/pkg/netguard"
)

// Clock is an injectable time source (useful for testing).
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// RealClock returns a real clock that uses time.Now().
func RealClock() Clock { return realClock{} }

// NewHTTPClient creates an http.Client with sensible defaults and an SSRF guard.
// Private/loopback targets are allowed (Ollama / local vLLM / internal services)
// but cloud metadata endpoints are always blocked, and resolved IPs are
// re-checked at dial time to defeat DNS rebinding and cross-host redirects.
//
// Callers that need a custom base *http.Transport should use
// netguard.GuardedTransport directly and preserve its DialContext.
func NewHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: netguard.GuardedTransport(nil, netguard.Local),
	}
}

// Context helpers for passing request IDs through context.
type ctxKey string

// In P00, middleware handles request_id at the HTTP layer.
// Future modules may add more context keys here.
