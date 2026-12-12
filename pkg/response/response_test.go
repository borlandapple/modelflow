package response

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

func TestSuccessList(t *testing.T) {
	rec := httptest.NewRecorder()
	SuccessList(rec, []string{"a", "b"}, 42)

	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items []string `json:"items"`
			Total int64    `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if body.Code != "OK" || body.Data.Total != 42 || len(body.Data.Items) != 2 {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestSuccessListNilItems(t *testing.T) {
	rec := httptest.NewRecorder()
	SuccessList(rec, nil, 0)
	var body struct {
		Data struct {
			Items []any `json:"items"`
			Total int64 `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Data.Items == nil || len(body.Data.Items) != 0 {
		t.Errorf("nil items should render empty array: %s", rec.Body.String())
	}
	if body.Data.Total != 0 {
		t.Errorf("total = %d", body.Data.Total)
	}
}

// TestFailHidesInternalDetail verifies M-3: plain/internal errors never leak
// SQL fragments, paths or upstream bodies, while stable 4xx messages survive.
func TestFailHidesInternalDetail(t *testing.T) {
	secret := `pq: relation "api_keys" does not exist at /srv/modelflow/internal`
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name:        "plain error is generalized",
			err:         fmt.Errorf("insert provider_configs: %s", secret),
			wantStatus:  http.StatusInternalServerError,
			wantCode:    string(apperrors.ErrInternal),
			wantMessage: genericInternalMessage,
		},
		{
			name:        "internal AppError hides its message",
			err:         apperrors.New(apperrors.ErrInternal, secret, nil),
			wantStatus:  http.StatusInternalServerError,
			wantCode:    string(apperrors.ErrInternal),
			wantMessage: genericInternalMessage,
		},
		{
			name:        "wrapped 5xx AppError hides its message",
			err:         fmt.Errorf("handler: %w", apperrors.New(apperrors.ErrProviderUnavailable, secret, nil)),
			wantStatus:  http.StatusServiceUnavailable,
			wantCode:    string(apperrors.ErrProviderUnavailable),
			wantMessage: genericInternalMessage,
		},
		{
			name:        "4xx AppError keeps stable message",
			err:         apperrors.New(apperrors.ErrInvalidParam, "name is required", nil),
			wantStatus:  http.StatusBadRequest,
			wantCode:    string(apperrors.ErrInvalidParam),
			wantMessage: "name is required",
		},
		{
			name:        "wrapped 4xx AppError keeps stable message",
			err:         fmt.Errorf("decode: %w", apperrors.New(apperrors.ErrForbidden, "forbidden", nil)),
			wantStatus:  http.StatusForbidden,
			wantCode:    string(apperrors.ErrForbidden),
			wantMessage: "forbidden",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			Fail(rec, tt.err)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			var body Response
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode: %v (%s)", err, rec.Body.String())
			}
			if body.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Code, tt.wantCode)
			}
			if body.Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", body.Message, tt.wantMessage)
			}
			if strings.Contains(body.Message, secret) {
				t.Errorf("internal detail leaked in message: %s", body.Message)
			}
		})
	}
}
