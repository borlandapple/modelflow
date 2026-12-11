package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/auth/repository"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// newTestRepos 连接本机开发库（不可用则 skip）。用一次性租户/用户隔离。
func newTestRepos(t *testing.T) (*repository.UserRepo, *repository.RoleRepo, *repository.APIKeyRepo,
	*repository.RefreshRepo, *database.DB) {
	t.Helper()
	db, err := database.New(database.Config{Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable", MaxOpen: 4, MaxIdle: 1})
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return repository.NewUserRepo(db), repository.NewRoleRepo(db),
		repository.NewAPIKeyRepo(db), repository.NewRefreshRepo(db), db
}

func cleanupUser(db *database.DB, id string) {
	ctx := context.Background()
	_, _ = db.ExecContext(ctx, `DELETE FROM iam_refresh_tokens WHERE user_id = $1::uuid`, id)
	_, _ = db.ExecContext(ctx, `DELETE FROM iam_users WHERE id = $1::uuid`, id)
}

func TestVerifier_JWTRevocation(t *testing.T) {
	users, roles, apikeys, _, db := newTestRepos(t)
	ctx := context.Background()

	adminRole, err := roles.Get(ctx, "00000000-0000-0000-0000-0000000000a1")
	if err != nil || adminRole == nil {
		t.Fatalf("builtin admin role missing (migration 0013 not applied?): %v", err)
	}
	viewerRole, err := roles.Get(ctx, "00000000-0000-0000-0000-0000000000a3")
	if err != nil || viewerRole == nil {
		t.Fatalf("builtin viewer role missing: %v", err)
	}

	pw, _ := HashPassword("integ-test-pw-123")
	u, err := users.Create(ctx, &repository.CreateUserInput{
		TenantID: "00000000-0000-0000-0000-000000000001", Email: "integ-revoke-" + idgen.NewShort() + "@test.local",
		FullName: "Integ Revoke", RoleID: adminRole.ID, PasswordHash: pw, RoleLabel: adminRole.Name,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { cleanupUser(db, u.ID) })

	tokens := NewTokenIssuer("integ-secret", time.Hour, "modelflow")
	v := NewVerifier(tokens, users, roles, apikeys)

	issue := func() string {
		tok, err := tokens.Issue(&atypes.Claims{Subject: u.ID, TenantID: u.TenantID, Email: u.Email,
			Role: u.Role, RoleID: u.RoleID})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	// 1. 正常令牌：通过，权限来自角色
	tok := issue()
	ac, err := v.VerifyBearer(ctx, tok)
	if err != nil || ac.UserID != u.ID || !atypes.HasPerm(ac.Permissions, "*") {
		t.Fatalf("verify valid: ac=%+v err=%v", ac, err)
	}
	if !ac.IsPlatformAdmin {
		t.Error("admin wildcard should set IsPlatformAdmin")
	}

	// 2. 改角色为 viewer → 旧令牌吊销（iat < tokens_valid_after）
	if _, found, err := users.Update(ctx, u.ID, &repository.UserUpdate{
		RoleID: &viewerRole.ID, RoleLabel: &viewerRole.Name}); err != nil || !found {
		t.Fatalf("update role: found=%v err=%v", found, err)
	}
	if err := users.BumpTokensValidAfter(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.VerifyBearer(ctx, tok); err == nil {
		t.Fatal("token issued before bump must be rejected")
	}

	// 3. 新令牌：viewer 权限（tokens_valid_after 推到下一秒边界，签发需越过该边界）
	time.Sleep(1100 * time.Millisecond)
	tok2 := issue()
	ac2, err := v.VerifyBearer(ctx, tok2)
	if err != nil {
		t.Fatalf("verify after reissue: %v", err)
	}
	if atypes.HasPerm(ac2.Permissions, "provider:write") || !atypes.HasPerm(ac2.Permissions, "dashboard:read") {
		t.Errorf("viewer perms wrong: %v", ac2.Permissions)
	}
	if ac2.IsPlatformAdmin {
		t.Error("viewer must not be platform admin")
	}

	// 4. 禁用用户 → 新令牌也拒绝
	if _, err := db.ExecContext(ctx, `UPDATE iam_users SET status='disabled' WHERE id=$1::uuid`, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.VerifyBearer(ctx, issue()); err == nil {
		t.Fatal("disabled user token must be rejected")
	}
}

func TestRefreshService_RotationAndReuse(t *testing.T) {
	users, roles, apikeys, refreshes, db := newTestRepos(t)
	ctx := context.Background()

	adminRole, err := roles.Get(ctx, "00000000-0000-0000-0000-0000000000a1")
	if err != nil || adminRole == nil {
		t.Fatalf("builtin roles missing (migration 0013 not applied?): %v", err)
	}
	pw, _ := HashPassword("integ-refresh-123")
	u, err := users.Create(ctx, &repository.CreateUserInput{
		TenantID: "00000000-0000-0000-0000-000000000001", Email: "integ-refresh-" + idgen.NewShort() + "@test.local",
		FullName: "Integ Refresh", RoleID: adminRole.ID, PasswordHash: pw, RoleLabel: adminRole.Name,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupUser(db, u.ID) })

	tokens := NewTokenIssuer("integ-secret", time.Hour, "modelflow")
	svc := NewRefreshService(tokens, refreshes, users, time.Hour, 48*time.Hour)

	first, err := svc.IssuePair(ctx, u)
	if err != nil || first.RefreshToken == "" || first.AccessToken == "" {
		t.Fatalf("issue pair: %v", err)
	}

	// 轮换：第一次使用成功并换发新对
	second, err := svc.Refresh(ctx, first.RefreshToken)
	if err != nil || second.RefreshToken == first.RefreshToken {
		t.Fatalf("rotation: %v", err)
	}

	// 重用检测：旧 refresh 再被出示 → 拒绝 + 新对也失效（族吊销）+ 用户全局下线
	if _, err := svc.Refresh(ctx, first.RefreshToken); err == nil {
		t.Fatal("reused refresh token must be rejected")
	}
	if _, err := svc.Refresh(ctx, second.RefreshToken); err == nil {
		t.Fatal("family must be revoked after reuse detection")
	}

	// 全局下线：旧 access JWT 被 Verifier 拒绝
	v := NewVerifier(tokens, users, roles, apikeys)
	if _, err := v.VerifyBearer(ctx, second.AccessToken); err == nil {
		t.Fatal("access token must be revoked after reuse detection bump")
	}
}

func TestAPIKeyRepo_OwnerQuotaStatusLifecycle(t *testing.T) {
	users, _, apikeys, _, db := newTestRepos(t)
	ctx := context.Background()

	// 专用 owner 用户（admin 角色），避免与共享库中 admin 名下既有 key 撞配额
	pw, _ := HashPassword("keyowner-123")
	owner, err := users.Create(ctx, &repository.CreateUserInput{
		TenantID: "00000000-0000-0000-0000-000000000001",
		Email:    "keyowner-" + idgen.NewShort() + "@test.local",
		FullName: "Key Owner", RoleID: "00000000-0000-0000-0000-0000000000a1",
		PasswordHash: pw, RoleLabel: "admin",
	})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM iam_api_keys WHERE user_id=$1::uuid`, owner.ID)
		_, _ = db.ExecContext(ctx, `DELETE FROM iam_users WHERE id=$1::uuid`, owner.ID)
	})

	key1, rec1, err := apikeys.Create(ctx, &repository.CreateKeyInput{
		TenantID: owner.TenantID, UserID: owner.ID, Name: "k1",
	})
	if err != nil || rec1 == nil || key1[:3] != "mf_" {
		t.Fatalf("create k1: %v", err)
	}
	if rec1.UserID != owner.ID || rec1.OwnerEmail == "" {
		t.Errorf("owner binding wrong: %+v", rec1)
	}
	if _, _, err := apikeys.Create(ctx, &repository.CreateKeyInput{
		TenantID: owner.TenantID, UserID: owner.ID, Name: "k2",
	}); err != nil {
		t.Fatalf("create k2: %v", err)
	}
	// 配额：第 3 把必须被拒
	if _, _, err := apikeys.Create(ctx, &repository.CreateKeyInput{
		TenantID: owner.TenantID, UserID: owner.ID, Name: "k3",
	}); !errors.Is(err, repository.ErrQuotaExceeded) {
		t.Fatalf("quota must reject 3rd key, got %v", err)
	}

	// 验证 owner 信息可解析（授权链路依赖）
	got, err := apikeys.ValidateHash(ctx, key1)
	if err != nil || got == nil || got.UserID != owner.ID {
		t.Fatalf("validate: %+v err=%v", got, err)
	}

	// 独立禁用 → 即时失效；再启用 → 恢复
	if ok, _, err := apikeys.SetStatus(ctx, rec1.ID, "disabled"); err != nil || !ok {
		t.Fatalf("disable: %v", err)
	}
	if g, _ := apikeys.ValidateHash(ctx, key1); g != nil {
		t.Fatal("disabled key must not validate")
	}
	if ok, _, err := apikeys.SetStatus(ctx, rec1.ID, "active"); err != nil || !ok {
		t.Fatalf("enable: %v", err)
	}
	if g, _ := apikeys.ValidateHash(ctx, key1); g == nil {
		t.Fatal("re-enabled key must validate")
	}

	// 生命周期级联：revoke-all-for-user 后全部失效
	if err := apikeys.RevokeAllForUser(ctx, owner.ID); err != nil {
		t.Fatal(err)
	}
	if g, _ := apikeys.ValidateHash(ctx, key1); g != nil {
		t.Fatal("revoked-by-cascade key must not validate")
	}
}
