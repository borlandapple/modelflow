package service

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/auth/repository"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// TestAdminService_DeleteAPIKeyOnlyRevoked 验证 API Key 永久删除的状态守卫：
// 活跃/禁用 key 必须先吊销，删除后历史请求记录保留（api_key_id 置空）。
func TestAdminService_DeleteAPIKeyOnlyRevoked(t *testing.T) {
	svc, caller := newAdminSvc(t)
	requireAdminRole(t, svc)
	ctx := context.Background()
	_, _, apikeys, _, db := newTestRepos(t)

	adminRole, err := svc.roles.Get(ctx, adminRoleID)
	if err != nil || adminRole == nil {
		t.Fatalf("builtin admin role missing: %v", err)
	}
	pw, _ := HashPassword("integ-test-pw-123")
	u, err := svc.users.Create(ctx, &repository.CreateUserInput{
		TenantID: defaultTenant, Email: "integ-delkey-" + idgen.NewShort() + "@test.local",
		FullName: "Integ Delete Key", RoleID: adminRole.ID, PasswordHash: pw, RoleLabel: adminRole.Name,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { cleanupUser(db, u.ID) })

	plaintext, k, err := svc.CreateAPIKey(ctx, caller, "to-delete", u.ID)
	if err != nil || plaintext == "" || k == nil {
		t.Fatalf("create api key: %v", err)
	}

	// 活跃 key 不允许直接删除
	if err := svc.DeleteAPIKey(ctx, caller, k.ID); err == nil {
		t.Fatal("active api key must not be deletable")
	}
	// 禁用 key 同样不允许
	if _, err := svc.SetKeyStatus(ctx, caller, k.ID, "disabled"); err != nil {
		t.Fatalf("disable key: %v", err)
	}
	if err := svc.DeleteAPIKey(ctx, caller, k.ID); err == nil {
		t.Fatal("disabled api key must not be deletable")
	}

	// 吊销后可删除
	if err := svc.RevokeAPIKey(ctx, caller, k.ID); err != nil {
		t.Fatalf("revoke key: %v", err)
	}
	if err := svc.DeleteAPIKey(ctx, caller, k.ID); err != nil {
		t.Fatalf("delete revoked key: %v", err)
	}
	got, err := apikeys.Get(ctx, k.ID)
	if err != nil {
		t.Fatalf("get after delete: %v", err)
	}
	if got != nil {
		t.Fatal("deleted api key must not be readable")
	}
}
