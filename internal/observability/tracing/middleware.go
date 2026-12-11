package tracing

import (
	"net/http"
	"strings"

	"github.com/modelflow/modelflow/pkg/middleware"
)

// WithTracing creates an HTTP middleware that starts a root span per request.
// When tracing is disabled it returns the original handler untouched, so there
// is literally zero per-request overhead.
func WithTracing(tracer *Tracer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if !tracer.Enabled() {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			if remote := ParseTraceparent(r.Header.Get("traceparent")); remote != nil {
				ctx = ContextWithRemote(ctx, remote)
			}
			ctx, span := tracer.Start(ctx, "http.server",
				Attr{Key: "http.method", Value: r.Method},
				Attr{Key: "http.route", Value: routeName(r.URL.Path)},
				Attr{Key: "request.id", Value: middleware.RequestIDFromContext(ctx)},
				Attr{Key: "trace.id", Value: middleware.TraceIDFromContext(ctx)},
			)
			defer span.End()

			if tp := Traceparent(span); tp != "" {
				w.Header().Set("traceparent", tp)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// routeName normalises a request path into a low-cardinality route name.
func routeName(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i, p := range parts {
		if looksLikeID(p) {
			parts[i] = ":id"
		}
	}
	return "/" + strings.Join(parts, "/")
}

func looksLikeID(s string) bool {
	if len(s) != 8 && len(s) != 16 && len(s) != 32 && len(s) != 36 {
		return false
	}
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') || r == '-' {
			continue
		}
		return false
	}
	return true
}
