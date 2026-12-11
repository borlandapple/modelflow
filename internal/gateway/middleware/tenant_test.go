package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
)

const (
	tenantA = "00000000-0000-0000-0000-000000000001"
	tenantB = "00000000-0000-0000-0000-000000000002"
)

// stubVerifier 返回固定 AuthContext，用于构造已认证请求。
type stubVerifier struct {
	auth *gwid.AuthContext
}

func (s stubVerifier) VerifyBearer(_ context.Context, _ string) (*gwid.AuthContext, error) {
	return s.auth, nil
}

// 经 NewAuth 中间件注入 AuthContext 后，在 handler 内调用 ResolveTenant。
func resolveViaAuth(t *testing.T, auth *gwid.AuthContext, queryTenant string, enforced bool) (string, int) {
	t.Helper()
	var got string
	h := NewAuth(stubVerifier{auth: auth}, enforced, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, err := ResolveTenant(r)
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		got = v
		w.WriteHeader(http.StatusOK)
	}))
	url := "/api/v1/providers"
	if queryTenant != "" {
		url += "?tenant_id=" + queryTenant
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	if auth != nil {
		req.Header.Set("Authorization", "Bearer test-token")
	}
	h.ServeHTTP(rec, req)
	return got, rec.Code
}

func TestResolveTenantAuthenticated(t *testing.T) {
	tests := []struct {
		name        string
		auth        *gwid.AuthContext
		queryTenant string
		wantTenant  string
		wantStatus  int
	}{
		{
			name:        "principal tenant when no query",
			auth:        &gwid.AuthContext{TenantID: tenantA, Permissions: []string{atypes.PermProviderRead}},
			wantTenant:  tenantA,
			wantStatus:  http.StatusOK,
		},
		{
			name:        "same tenant query allowed",
			auth:        &gwid.AuthContext{TenantID: tenantA, Permissions: []string{atypes.PermProviderRead}},
			queryTenant: tenantA,
			wantTenant:  tenantA,
			wantStatus:  http.StatusOK,
		},
		{
			name:        "other tenant query forbidden without switch",
			auth:        &gwid.AuthContext{TenantID: tenantA, Permissions: []string{atypes.PermProviderRead}},
			queryTenant: tenantB,
			wantStatus:  http.StatusForbidden,
		},
		{
			name: "other tenant query allowed with switch",
			auth: &gwid.AuthContext{
				TenantID: tenantA, Permissions: []string{atypes.PermProviderRead, atypes.PermTenantSwitch},
			},
			queryTenant: tenantB,
			wantTenant:  tenantB,
			wantStatus:  http.StatusOK,
		},
		{
			name: "wildcard admin allowed to switch",
			auth: &gwid.AuthContext{
				TenantID: tenantA, Permissions: []string{atypes.PermWildcard},
			},
			queryTenant: tenantB,
			wantTenant:  tenantB,
			wantStatus:  http.StatusOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, status := resolveViaAuth(t, tt.auth, tt.queryTenant, true)
			if status != tt.wantStatus {
				t.Fatalf("status = %d, want %d", status, tt.wantStatus)
			}
			if status == http.StatusOK && got != tt.wantTenant {
				t.Fatalf("tenant = %q, want %q", got, tt.wantTenant)
			}
		})
	}
}

func TestResolveTenantUnauthenticated(t *testing.T) {
	// 未认证（dev 冒烟，enforced=false）时 ResolveTenant 直接透传 query 租户，由调用方决定是否兜底。
	got, status := resolveViaAuth(t, nil, tenantB, false)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if got != tenantB {
		t.Fatalf("tenant = %q, want %q", got, tenantB)
	}
}

// 确认通配权限常量名存在，避免测试与权限定义漂移。
func TestPermissionConstants(t *testing.T) {
	if atypes.PermWildcard == "" || atypes.PermTenantSwitch == "" || atypes.PermProviderRead == "" {
		t.Fatal("permission constants must not be empty")
	}
}
