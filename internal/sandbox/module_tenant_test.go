package sandbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	atypes "github.com/modelflow/modelflow/internal/auth/types"
	"github.com/modelflow/modelflow/internal/database"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/pkg/idgen"
)

const (
	tenantSelf  = "00000000-0000-0000-0000-000000000001"
	tenantOther = "00000000-0000-0000-0000-000000000002"
)

type tenantVerifier struct{ tenantID string }

func (v tenantVerifier) VerifyBearer(context.Context, string) (*gwid.AuthContext, error) {
	return &gwid.AuthContext{
		TenantID: v.tenantID, Permissions: []string{"sandbox:read"}, PrincipalType: "user",
	}, nil
}

// TestListJobsCannotTargetOtherTenant 覆盖原漏洞：普通主体传他人 tenant_id 必须 403。
func TestListJobsCannotTargetOtherTenant(t *testing.T) {
	// 权限校验在 handler 入口即返回，不会触及 repo；传空壳 DB 满足构造约束即可。
	h, err := NewModule(&database.DB{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := gwmw.NewAuth(tenantVerifier{tenantID: tenantSelf}, true, nil)(
		http.HandlerFunc(h.listJobs))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/sandbox/jobs?tenant_id="+tenantOther, nil)
	req.Header.Set("Authorization", "Bearer test-token")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

// TestGetJobRejectsCrossTenantOwner 覆盖原漏洞：按 ID 读取他租户作业必须 404。
// 用真实 DB 构造一条属于他租户的作业；DB 不可用时跳过（沿用项目集成测试惯例）。
func TestGetJobRejectsCrossTenantOwner(t *testing.T) {
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 10, MaxIdle: 2,
	})
	if err != nil {
		t.Skipf("postgres unavailable, skipping: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	jobID := idgen.New()
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM sandbox_jobs WHERE id = $1::uuid`, jobID)
	})
	if _, err := db.ExecContext(ctx, `
		INSERT INTO sandbox_jobs (id, tenant_id, language, status, source_sha256, source_bytes)
		VALUES ($1, $2, 'go', 'queued', 'abc', 3)`, jobID, tenantOther); err != nil {
		t.Skipf("cannot seed sandbox_jobs: %v", err)
	}

	h, err := NewModule(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := gwmw.NewAuth(tenantVerifier{tenantID: tenantSelf}, true, nil)(
		http.HandlerFunc(h.getJob))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/sandbox/jobs/"+jobID, nil)
	req.Header.Set("Authorization", "Bearer test-token")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// 确保权限常量在测试中被引用，避免 lint 未使用导入。
var _ = atypes.PermSandboxRead
