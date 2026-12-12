package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	atypes "github.com/modelflow/modelflow/internal/auth/types"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
)

// apiKeyVerifier 模拟一个继承 owner 全部权限（含通配符）的 API Key 主体。
type apiKeyVerifier struct{}

func (apiKeyVerifier) VerifyBearer(_ context.Context, _ string) (*gwid.AuthContext, error) {
	return &gwid.AuthContext{
		PrincipalType: "api_key",
		TenantID:      "00000000-0000-0000-0000-000000000001",
		AuthType:      "api_key",
		Permissions:   []string{atypes.PermWildcard},
	}, nil
}

// TestAPIKeyCannotAccessControlPlane 覆盖 L-4：即便 API Key 继承了 owner 的
// 全部权限（含 *），也不得访问 /api/v1/** 控制面；数据面 /v1/** 与公开路径不受影响。
func TestAPIKeyCannotAccessControlPlane(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := NewAuth(apiKeyVerifier{}, true)(next)

	cases := []struct {
		name string
		method, path string
		want int
	}{
		{"api key cannot read control plane", http.MethodGet, "/api/v1/models", http.StatusForbidden},
		{"api key cannot write control plane", http.MethodPost, "/api/v1/providers", http.StatusForbidden},
		{"api key cannot read users", http.MethodGet, "/api/v1/users", http.StatusForbidden},
		{"api key still reaches data plane", http.MethodPost, "/v1/chat/completions", http.StatusOK},
		{"public config still reachable", http.MethodGet, "/api/v1/config/public", http.StatusOK},
		{"non-API path still reachable", http.MethodGet, "/health", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer mf_test_api_key")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s %s: status = %d, want %d; body=%s", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
