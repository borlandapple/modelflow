// Package middleware provides reusable HTTP middleware for the Gateway.
package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelflow/modelflow/pkg/idgen"
)

type ctxKey string

const (
	requestIDKey ctxKey = "request_id"
	traceIDKey   ctxKey = "trace_id"
)

// WithRequestID returns middleware that injects/generates a request ID.
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := r.Header.Get("X-Request-ID")
		if rid == "" {
			rid = idgen.NewShort()
		}
		ctx := context.WithValue(r.Context(), requestIDKey, rid)
		w.Header().Set("X-Request-ID", rid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// WithTraceID returns middleware that injects a trace ID.
func WithTraceID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tid := r.Header.Get("X-Trace-ID")
		if tid == "" {
			tid = idgen.New()
		}
		ctx := context.WithValue(r.Context(), traceIDKey, tid)
		w.Header().Set("X-Trace-ID", tid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestIDFromContext extracts the request ID from context.
func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

// TraceIDFromContext extracts the trace ID from context.
func TraceIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(traceIDKey).(string); ok {
		return v
	}
	return ""
}

// WithRecovery returns middleware that catches panics and returns 500.
func WithRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered",
					"panic", rec,
					"request_id", RequestIDFromContext(r.Context()),
					"url", r.URL.String(),
				)
				http.Error(w, `{"code":"INTERNAL_ERROR","message":"internal server error"}`, http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// WithCORS returns middleware that sets CORS headers.
//
// allowOrigins is either "*" (wildcard, allowed only outside production — see
// config.validate) or a comma-separated list of exact origins. When a list is
// configured, the request Origin is matched exactly and echoed back only on a
// hit; unknown origins receive no Access-Control-Allow-Origin header. This
// prevents arbitrary sites from reading authenticated API responses (F-7).
// Cookies are never exposed cross-origin: Access-Control-Allow-Credentials is
// intentionally not set (refresh token stays in a SameSite=Strict cookie).
func WithCORS(allowOrigins string) func(http.Handler) http.Handler {
	origins := parseOrigins(allowOrigins)
	wildcard := origins["*"]
	delete(origins, "*")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			allowed := ""
			if wildcard {
				allowed = "*"
			} else if origin != "" && origins[origin] {
				allowed = origin
			}

			if allowed != "" {
				w.Header().Set("Access-Control-Allow-Origin", allowed)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, X-Trace-ID")
				w.Header().Set("Access-Control-Max-Age", "86400")
				if !wildcard {
					w.Header().Add("Vary", "Origin")
				}
			}
			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// parseOrigins splits a comma/whitespace separated origin list into a set.
func parseOrigins(raw string) map[string]bool {
	set := make(map[string]bool)
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	}) {
		if p := strings.TrimSpace(part); p != "" {
			set[p] = true
		}
	}
	return set
}

// WithAccessLog returns middleware that logs each request.
func WithAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		slog.Info("http request",
			"method", r.Method,
			"url", r.URL.String(),
			"request_id", RequestIDFromContext(r.Context()),
			"latency", time.Since(start),
			"remote", r.RemoteAddr,
		)
	})
}
