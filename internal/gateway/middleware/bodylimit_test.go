package middleware

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

func TestWithBodyLimit_ContentLengthReject(t *testing.T) {
	var called bool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true })
	handler := WithBodyLimit(1024)(next)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("x"))
	req.ContentLength = 2048 // declared larger than cap
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if called {
		t.Error("handler should not run for oversized declared body")
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	e, _ := body["error"].(map[string]any)
	if e == nil || e["code"] != "request_too_large" {
		t.Errorf("unexpected OpenAI error body: %s", rec.Body.String())
	}
}

func TestWithBodyLimit_AnthropicFormat(t *testing.T) {
	handler := WithBodyLimit(16)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader("x"))
	req.ContentLength = 64
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["type"] != "error" {
		t.Errorf("unexpected Anthropic error body: %s", rec.Body.String())
	}
}

func TestWithBodyLimit_ChunkedHardCap(t *testing.T) {
	// Chunked body: ContentLength = -1, so MaxBytesReader enforces the cap.
	// DecodeJSON must translate the MaxBytesError into a 413 AppError.
	const cap = 32
	handler := WithBodyLimit(cap)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var target map[string]any
		err := DecodeJSON(r, &target)
		if err == nil {
			t.Error("expected decode error for oversized chunked body")
			return
		}
		var appErr *apperrors.AppError
		if !errors.As(err, &appErr) {
			t.Fatalf("error not AppError: %v", err)
		}
		if appErr.Code != apperrors.ErrRequestBodyTooLarge {
			t.Errorf("code = %s, want %s", appErr.Code, apperrors.ErrRequestBodyTooLarge)
		}
		if appErr.HTTPStatus() != http.StatusRequestEntityTooLarge {
			t.Errorf("status = %d, want 413", appErr.HTTPStatus())
		}
	}))

	payload := `{"data":"` + strings.Repeat("a", 128) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(payload))
	req.ContentLength = -1 // unknown length, exercises MaxBytesReader
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
}

func TestWithBodyLimit_Disabled(t *testing.T) {
	var called bool
	handler := WithBodyLimit(0)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("anything"))
	req.ContentLength = 1 << 30
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if !called {
		t.Error("disabled limit must pass through to handler")
	}
}
