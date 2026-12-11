package service

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/auth/repository"
	"github.com/modelflow/modelflow/pkg/idgen"
)

const adminRoleID = "00000000-0000-0000-0000-0000000000a1"
const defaultTenant = "00000000-0000-0000-0000-000000000001"
const seededAdminUser = "00000000-0000-0000-0000-000000000002"

func newAdminSvc(t *testing.T) (*AdminService, Caller) {
	t.Helper()
	users, roles, apikeys, _, db := newTestRepos(t)
	svc := NewAdminService(users, roles, apikeys,
		repository.NewTenantRepo(db), repository.NewRefreshRepo(db))
	caller := Caller{UserID: seededAdminUser, TenantID: defaultTenant, IsPlatformAdmin: true}
	return svc, caller
}

// 确保内置 admin 角色存在（迁移 0013 已应用）；连上库却缺种子属迁移故障，必须失败。
func requireAdminRole(t *testing.T, svc *AdminService) {
	t.Helper()
	r, err := svc.roles.Get(context.Background(), adminRoleID)
	if err != nil || r == nil {
		t.Fatalf("builtin admin role missing (migration 0013 not applied?): %v", err)
	}
}

func TestAdminService_CreateUserEmailValidation(t *testing.T) {
	svc, caller := newAdminSvc(t)
	requireAdminRole(t, svc)
	ctx := context.Background()
	if _, err := svc.CreateUser(ctx, caller, &CreateUserInput{
		Email: "not-an-email", FullName: "x", RoleID: adminRoleID,
		Password: "goodpass123", TenantID: defaultTenant,
	}); err == nil {
		t.Fatal("invalid email must be rejected")
	}
	// 太短口令被拒
	if _, err := svc.CreateUser(ctx, caller, &CreateUserInput{
		Email: "ok-" + idgen.NewShort() + "@test.local", RoleID: adminRoleID,
		Password: "short", TenantID: defaultTenant,
	}); err == nil {
		t.Fatal("short password must be rejected")
	}
}

func TestAdminService_TenantIsolation(t *testing.T) {
	svc, _ := newAdminSvc(t)
	requireAdminRole(t, svc)
	ctx := context.Background()
	// 非平台管理员、且不属于目标用户租户 → 禁止读取 seededAdminUser(001)
	restricted := Caller{UserID: "u-x", TenantID: "aaaaaaaa-0000-0000-0000-000000000001", IsPlatformAdmin: false}
	if _, err := svc.GetUser(ctx, restricted, seededAdminUser); err == nil {
		t.Fatal("cross-tenant read must be forbidden for non-platform-admin")
	}
}

func TestAdminService_SelfProtection(t *testing.T) {
	svc, caller := newAdminSvc(t)
	requireAdminRole(t, svc)
	ctx := context.Background()
	// 不能删自己 / 禁用自己（caller.UserID == seededAdminUser）
	if err := svc.DeleteUser(ctx, caller, seededAdminUser); err == nil {
		t.Fatal("cannot delete own account")
	}
	if _, err := svc.SetStatus(ctx, caller, seededAdminUser, "disabled"); err == nil {
		t.Fatal("cannot disable own account")
	}
}

func TestAdminService_LastAdminGuard(t *testing.T) {
	svc, caller := newAdminSvc(t)
	requireAdminRole(t, svc)
	ctx := context.Background()
	// 独立租户，造唯一 admin，验证降级/禁用/删除被锁死保护拒绝（与共享库状态无关）
	slug := "lastadm-" + idgen.NewShort()
	ten, err := svc.tenants.Create(ctx, "last-admin tenant", slug)
	if err != nil {
		t.Fatalf("tenant create failed: %v", err)
	}

	pw, _ := HashPassword("sole-admin-123")
	singleAdmin, err := svc.CreateUser(ctx, caller, &CreateUserInput{
		Email: "sole-" + slug + "@t.local", FullName: "Sole Admin",
		RoleID: adminRoleID, Password: pw, TenantID: ten.ID,
	})
	if err != nil {
		t.Fatalf("create sole admin: %v", err)
	}
	t.Cleanup(func() { _ = svc.DeleteUser(ctx, caller, singleAdmin.ID) })

	viewerRole := "00000000-0000-0000-0000-0000000000a3"
	if _, err := svc.AssignRole(ctx, caller, singleAdmin.ID, viewerRole); err == nil {
		t.Fatal("demoting the last active admin must be blocked")
	}
	if _, err := svc.SetStatus(ctx, caller, singleAdmin.ID, "disabled"); err == nil {
		t.Fatal("disabling the last active admin must be blocked")
	}
	if err := svc.DeleteUser(ctx, caller, singleAdmin.ID); err == nil {
		t.Fatal("deleting the last active admin must be blocked")
	}
}

func TestAdminService_RoleTenantBinding(t *testing.T) {
	svc, caller := newAdminSvc(t)
	requireAdminRole(t, svc)
	ctx := context.Background()
	// 用不存在的 role → 拒
	if _, err := svc.AssignRole(ctx, caller, seededAdminUser, "00000000-0000-0000-0000-0000000000zz"); err == nil {
		t.Fatal("nonexistent role must be rejected")
	}
	// 建同租户自定义角色并分配给自己会触发 last-admin 保护 → 用另一个新建用户验证绑定 OK
	pw, _ := HashPassword("bind-test-123")
	u, err := svc.CreateUser(ctx, caller, &CreateUserInput{
		Email: "bind-" + idgen.NewShort() + "@test.local", FullName: "Bind",
		RoleID: adminRoleID, Password: pw, TenantID: defaultTenant,
	})
	if err != nil {
		t.Fatalf("create helper user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = svc.users.Delete(ctx, u.ID)
	})
	custom, err := svc.CreateRole(ctx, defaultTenant, "bind-role-"+idgen.NewShort(), "d", []string{"dashboard:read"})
	if err != nil {
		t.Fatalf("create custom role: %v", err)
	}
	t.Cleanup(func() { _ = svc.DeleteRole(ctx, custom.ID) })
	if _, err := svc.AssignRole(ctx, caller, u.ID, custom.ID); err != nil {
		t.Fatalf("same-tenant custom role assign should succeed: %v", err)
	}
}
