package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/alert/repository"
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
		TenantID: v.tenantID, Permissions: []string{"alert:read", "alert:write"}, PrincipalType: "user",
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

// TestListEventsCannotTargetOtherTenant 覆盖原漏洞：query 指定他人租户必须 403。
func TestListEventsCannotTargetOtherTenant(t *testing.T) {
	h := NewHandler(nil, nil)
	handler := authWrap(h.ListEvents, tenantSelf)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, authedRequest(http.MethodGet,
		"/api/v1/alerts/events?tenant_id="+tenantOther, ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

// TestDeleteRuleRequiresTenant 覆盖原漏洞：删除端点必须经认证并解析目标租户（未带 token 时 401）。
func TestDeleteRuleRequiresTenant(t *testing.T) {
	h := NewHandler(nil, nil)
	handler := authWrap(h.DeleteRule, tenantSelf)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodDelete, "/api/v1/alerts/rules/"+tenantOther, nil)
	handler.ServeHTTP(rec, r)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

// TestSaveRuleIgnoresBodyTenant 覆盖原漏洞：body 指定他人租户时，落库归属必须是认证主体租户。
// 沿用项目惯例：连本机 Postgres，不可用时跳过。
func TestSaveRuleIgnoresBodyTenant(t *testing.T) {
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
	ruleID := idgen.New()
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM alert_rules WHERE id = $1::uuid`, ruleID)
	})

	repo := repository.New(db)
	h := NewHandler(repo, nil)
	handler := authWrap(h.SaveRule, tenantSelf)

	body := `{"id":"` + ruleID + `","tenant_id":"` + tenantOther +
		`","name":"tenant-isolation-test","kind":"budget_threshold","threshold":0.9}`
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, authedRequest(http.MethodPost, "/api/v1/alerts/rules", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	owner, ok, err := repo.RuleOwner(ctx, ruleID)
	if err != nil || !ok {
		t.Fatalf("rule not persisted: owner=%q ok=%v err=%v", owner, ok, err)
	}
	if owner != tenantSelf {
		t.Fatalf("persisted tenant = %q, want %q (body tenant_id must be ignored)", owner, tenantSelf)
	}
}
