package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	atypes "github.com/modelflow/modelflow/internal/auth/types"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
)

// F2-13：路径段边界匹配 + 具体规则优先；batch-delete 必须要求 model:delete。
func TestRequiredPermForExactBoundary(t *testing.T) {
	cases := []struct {
		method, path, want string
		matched            bool
	}{
		{"POST", "/api/v1/models/batch-delete", atypes.PermModelDelete, true},
		{"POST", "/api/v1/models/sync", atypes.PermModelWrite, true},
		{"DELETE", "/api/v1/models/00000000-0000-0000-0000-000000000001", atypes.PermModelDelete, true},
		{"GET", "/api/v1/models", atypes.PermModelRead, true},
		{"POST", "/api/v1/quality/profiles/refresh", atypes.PermQualityWrite, true},
		// 只读语义的 POST 工具端点按 read 权限放行；真写端点仍要求 write。
		{"POST", "/api/v1/prompts/validate", atypes.PermPromptRead, true},
		{"POST", "/api/v1/prompts/templates/builtin-system/render", atypes.PermPromptRead, true},
		{"POST", "/api/v1/prompts/templates/00000000-0000-0000-0000-000000000001/render", atypes.PermPromptRead, true},
		{"POST", "/api/v1/prompts/templates", atypes.PermPromptWrite, true},
		{"POST", "/api/v1/prompts/optimize", atypes.PermPromptWrite, true},
		{"POST", "/api/v1/prompts/context/compress", atypes.PermPromptWrite, true},
		// 不存在的前缀变体不应被误匹配（原裸 HasPrefix 的漏洞）。
		{"GET", "/api/v1/models-extra", "", false},
	}
	for _, c := range cases {
		matched, perm := requiredPermFor(c.method, c.path)
		if matched != c.matched || perm != c.want {
			t.Errorf("requiredPermFor(%s,%s) = (%v,%q), want (%v,%q)",
				c.method, c.path, matched, perm, c.matched, c.want)
		}
	}
}

// fakeVerifier 返回固定权限集，用于验证 authzTable 的控制面授权判定。
type fakeVerifier struct{ perms []string }

func (f fakeVerifier) VerifyBearer(_ context.Context, _ string) (*gwid.AuthContext, error) {
	return &gwid.AuthContext{
		PrincipalType: "user",
		TenantID:      "00000000-0000-0000-0000-000000000001",
		AuthType:      "jwt",
		Permissions:   f.perms,
	}, nil
}

func TestQualityWriteRequiresPermission(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		perms  []string
		want   int
	}{
		{
			name: "viewer cannot update quality weights", method: http.MethodPut,
			path: "/api/v1/quality/profiles/weights", perms: []string{atypes.PermQualityRead}, want: http.StatusForbidden,
		},
		{
			name: "api key with chat only cannot update weights", method: http.MethodPut,
			path: "/api/v1/quality/profiles/weights", perms: []string{atypes.PermChatExecute}, want: http.StatusForbidden,
		},
		{
			name: "quality write can update weights", method: http.MethodPut,
			path: "/api/v1/quality/profiles/weights", perms: []string{atypes.PermQualityRead, atypes.PermQualityWrite}, want: http.StatusOK,
		},
		{
			name: "viewer cannot refresh profile", method: http.MethodPost,
			path: "/api/v1/quality/profiles/refresh", perms: []string{atypes.PermQualityRead}, want: http.StatusForbidden,
		},
		{
			name: "quality write can refresh profile", method: http.MethodPost,
			path: "/api/v1/quality/profiles/refresh", perms: []string{atypes.PermQualityWrite}, want: http.StatusOK,
		},
		{
			name: "viewer cannot read sandbox jobs", method: http.MethodGet,
			path: "/api/v1/sandbox/jobs", perms: []string{atypes.PermDashboardRead}, want: http.StatusForbidden,
		},
		{
			name: "sandbox read can read jobs", method: http.MethodGet,
			path: "/api/v1/sandbox/jobs", perms: []string{atypes.PermSandboxRead}, want: http.StatusOK,
		},
		{
			name: "quality read still works", method: http.MethodGet,
			path: "/api/v1/quality/results", perms: []string{atypes.PermQualityRead}, want: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewAuth(fakeVerifier{perms: tc.perms}, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer test-token")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s %s: status = %d, want %d; body=%s", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestUnregisteredWriteEndpointRejected(t *testing.T) {
	// 新增的未知写端点若漏挂权限码，不得退化为「只要登录就能写」。
	h := NewAuth(fakeVerifier{perms: []string{atypes.PermWildcard}}, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodPost, "/api/v1/future/write", http.StatusForbidden},
		{http.MethodPut, "/api/v1/quality/future/setting", http.StatusForbidden},
		{http.MethodGet, "/api/v1/future/read", http.StatusOK}, // 只读未登记仍放行
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer test-token")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s %s: status = %d, want %d; body=%s", tc.method, tc.path, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestNewPermissionsInCatalog(t *testing.T) {
	foundWrite, foundSandbox := false, false
	for _, p := range atypes.AllPermissions {
		switch p {
		case atypes.PermQualityWrite:
			foundWrite = true
		case atypes.PermSandboxRead:
			foundSandbox = true
		}
	}
	if !foundWrite || !foundSandbox {
		t.Fatalf("AllPermissions missing new perms: quality:write=%v sandbox:read=%v", foundWrite, foundSandbox)
	}
}

func TestIsControlWriteMethod(t *testing.T) {
	for method, want := range map[string]bool{
		http.MethodGet: false, http.MethodHead: false, http.MethodOptions: false,
		http.MethodPost: true, http.MethodPut: true, http.MethodPatch: true, http.MethodDelete: true,
	} {
		if got := isControlWriteMethod(method); got != want {
			t.Errorf("isControlWriteMethod(%s) = %v, want %v", method, got, want)
		}
	}
}
