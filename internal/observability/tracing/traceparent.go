package tracing

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// ParseTraceparent parses a W3C traceparent header
// ("00-<32 hex trace-id>-<16 hex span-id>-<2 hex flags>").
// It returns nil for malformed or unsupported versions.
func ParseTraceparent(header string) *RemoteContext {
	parts := strings.Split(strings.TrimSpace(header), "-")
	if len(parts) != 4 || parts[0] != "00" {
		return nil
	}
	if len(parts[1]) != 32 || len(parts[2]) != 16 || len(parts[3]) != 2 {
		return nil
	}
	var traceID [16]byte
	var spanID [8]byte
	tb, err := hex.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	sb, err := hex.DecodeString(parts[2])
	if err != nil {
		return nil
	}
	flags, err := hex.DecodeString(parts[3])
	if err != nil {
		return nil
	}
	copy(traceID[:], tb)
	copy(spanID[:], sb)
	if traceID == [16]byte{} || spanID == [8]byte{} {
		return nil
	}
	return &RemoteContext{TraceID: traceID, SpanID: spanID, Flags: flags[0]}
}

// Traceparent returns the span's W3C traceparent header value, suitable for
// propagating to downstream services. It is nil-safe for noop spans.
func Traceparent(s Span) string {
	p, ok := s.(*recordingSpan)
	if !ok || p == nil {
		return ""
	}
	flags := byte(0)
	if p.sampled {
		flags = 1
	}
	return "00-" + hex.EncodeToString(p.traceID[:]) + "-" + hex.EncodeToString(p.spanID[:]) + "-" + hex.EncodeToString([]byte{flags})
}

// NewTraceID generates a random 16-byte W3C trace ID. All-zero is invalid.
func NewTraceID() [16]byte {
	var id [16]byte
	for {
		_, _ = rand.Read(id[:])
		if id != [16]byte{} {
			return id
		}
	}
}
