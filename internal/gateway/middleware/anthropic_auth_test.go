package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// captureVerifier records the token passed to VerifyBearer.
type captureVerifier struct{ token string }

func (c *captureVerifier) VerifyBearer(_ context.Context, token string) (*gwid.AuthContext, error) {
	c.token = token
	return &gwid.AuthContext{PrincipalType: "api_key", TenantID: "t1"}, nil
}

func TestAuthenticateXAPIKey(t *testing.T) {
	v := &captureVerifier{}
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req.Header.Set("x-api-key", "mf_dev_key_123")
	if _, err := authenticate(req, v); err != nil {
		t.Fatalf("x-api-key rejected: %v", err)
	}
	if v.token != "mf_dev_key_123" {
		t.Fatalf("token=%q", v.token)
	}
}

func TestAuthenticateBearerTakesPriority(t *testing.T) {
	v := &captureVerifier{}
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req.Header.Set("Authorization", "Bearer mf_bearer")
	req.Header.Set("x-api-key", "mf_xapi")
	if _, err := authenticate(req, v); err != nil {
		t.Fatal(err)
	}
	if v.token != "mf_bearer" {
		t.Fatalf("bearer must win: token=%q", v.token)
	}
}

func TestAuthenticateMissing(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	if _, err := authenticate(req, &captureVerifier{}); err == nil {
		t.Fatal("expected authentication required")
	}
}

func TestAuthenticateBadBearerNoFallback(t *testing.T) {
	// A malformed Authorization header must not silently fall back to x-api-key.
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req.Header.Set("Authorization", "Basic abc")
	req.Header.Set("x-api-key", "mf_xapi")
	_, err := authenticate(req, &captureVerifier{})
	if err == nil {
		t.Fatal("expected error for malformed Authorization")
	}
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected AppError, got %T", err)
	}
}
