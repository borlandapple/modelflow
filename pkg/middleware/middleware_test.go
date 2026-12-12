package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

// TestWithCORSExactOrigin verifies F-7: only exact-matching origins are echoed.
func TestWithCORSExactOrigin(t *testing.T) {
	h := WithCORS("https://app.example.com, https://admin.example.com")(okHandler())

	tests := []struct {
		name       string
		origin     string
		wantHeader string
	}{
		{"first allowed", "https://app.example.com", "https://app.example.com"},
		{"second allowed", "https://admin.example.com", "https://admin.example.com"},
		{"unknown origin", "https://evil.example.com", ""},
		{"suffix trick", "https://app.example.com.evil.com", ""},
		{"no origin header", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/models", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.wantHeader {
				t.Errorf("ACAO = %q, want %q", got, tt.wantHeader)
			}
			if tt.wantHeader != "" {
				if got := rec.Header().Get("Vary"); got != "Origin" {
					t.Errorf("Vary = %q, want Origin", got)
				}
			}
			// Credentials must never be exposed cross-origin.
			if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
				t.Errorf("unexpected ACAC header: %q", got)
			}
		})
	}
}

func TestWithCORSWildcard(t *testing.T) {
	h := WithCORS("*")(okHandler())
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set("Origin", "https://anything.example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("ACAO = %q, want *", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("wildcard must not enable credentials, got %q", got)
	}
}

func TestWithCORSPreflight(t *testing.T) {
	h := WithCORS("https://app.example.com")(okHandler())
	req := httptest.NewRequest(http.MethodOptions, "/v1/chat/completions", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Errorf("preflight status = %d, want 204", rec.Code)
	}
}
