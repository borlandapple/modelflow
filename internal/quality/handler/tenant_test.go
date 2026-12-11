package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/quality/repository"
	"github.com/modelflow/modelflow/pkg/idgen"
)

const (
	tenantSelf  = "00000000-0000-0000-0000-000000000001"
	tenantOther = "00000000-0000-0000-0000-000000000002"
)

type tenantVerifier struct{ tenantID string }

func (v tenantVerifier) VerifyBearer(context.Context, string) (*gwid.AuthContext, error) {
	return &gwid.AuthContext{
		TenantID: v.tenantID, Permissions: []string{"quality:read", "quality:write"}, PrincipalType: "user",
	}, nil
}

func authWrap(h http.HandlerFunc, tenant string) http.Handler {
	return gwmw.NewAuth(tenantVerifier{tenantID: tenant}, true, nil)(h)
}

func authedRequest(method, url, body string) *http.Request {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, url, nil)
	} else {
		r = httptest.NewRequest(method, url, strings.NewReader(body))
	}
	r.Header.Set("Authorization", "Bearer test-token")
	r.Header.Set("Content-Type", "application/json")
	return r
}

// TestListProfilesCannotTargetOtherTenant 覆盖原漏洞：query 指定他人租户必须 403。
func TestListProfilesCannotTargetOtherTenant(t *testing.T) {
	h := NewHandler(nil, nil, &repository.ProfileRepo{})
	rec := httptest.NewRecorder()
	authWrap(h.ListProfiles, tenantSelf).ServeHTTP(rec,
		authedRequest(http.MethodGet, "/api/v1/quality/profiles?tenant_id="+tenantOther, ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

// TestUpdateProfileWeightsIgnoresBodyTenant 覆盖原漏洞：body 指定他人租户时，
// 画像写入归属必须是认证主体租户（沿用项目集成测试惯例，PG 不可用则跳过）。
func TestUpdateProfileWeightsIgnoresBodyTenant(t *testing.T) {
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
	modelID := idgen.New()
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx,
			`DELETE FROM model_quality_profiles WHERE model_id = $1::uuid`, modelID)
	})
	repo := repository.NewProfileRepo(db)
	h := NewHandler(nil, nil, repo)

	body := `{"tenant_id":"` + tenantOther + `","model_id":"` + modelID +
		`","task_type":"general","dimension_weights":{"accuracy":1}}`
	rec := httptest.NewRecorder()
	authWrap(h.UpdateProfileWeights, tenantSelf).ServeHTTP(rec,
		authedRequest(http.MethodPut, "/api/v1/quality/profiles/weights", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	// 用认证主体租户查询应命中；用 body 里的他人租户查询应为空。
	mine, err := repo.List(ctx, repository.ProfileFilter{TenantID: tenantSelf, ModelID: modelID})
	if err != nil || len(mine) == 0 {
		t.Fatalf("profile not written under self tenant: err=%v len=%d", err, len(mine))
	}
	theirs, err := repo.List(ctx, repository.ProfileFilter{TenantID: tenantOther, ModelID: modelID})
	if err != nil {
		t.Fatal(err)
	}
	if len(theirs) != 0 {
		t.Fatalf("profile leaked into body tenant: len=%d", len(theirs))
	}
}
