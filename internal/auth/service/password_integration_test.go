package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/auth/repository"
	"github.com/modelflow/modelflow/pkg/idgen"
	"golang.org/x/crypto/bcrypt"
)

// TestLoginUpgradesLegacyBcryptHash 验证真实库上的过渡路径：旧 bcrypt 用户无需重设口令，
// 首次登录成功后 password_hash 被静默替换为 Argon2id。
func TestLoginUpgradesLegacyBcryptHash(t *testing.T) {
	users, roles, _, refreshes, db := newTestRepos(t)
	ctx := context.Background()
	role, err := roles.Get(ctx, "00000000-0000-0000-0000-0000000000a1")
	if err != nil || role == nil {
		t.Fatalf("builtin admin role missing (migration 0013 not applied?): %v", err)
	}
	legacy, err := bcrypt.GenerateFromPassword([]byte("legacy-login-pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	email := "legacy-login-" + idgen.NewShort() + "@test.local"
	u, err := users.Create(ctx, &repository.CreateUserInput{
		TenantID: "00000000-0000-0000-0000-000000000001", Email: email,
		FullName: "Legacy Login", RoleID: role.ID, PasswordHash: string(legacy), RoleLabel: role.Name,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { cleanupUser(db, u.ID) })

	tokens := NewTokenIssuer("legacy-login-secret", time.Hour, "modelflow")
	login := NewLoginService(users, roles, NewRefreshService(tokens, refreshes, users, time.Hour, 24*time.Hour))
	if _, err := login.Login(ctx, email, "legacy-login-pw"); err != nil {
		t.Fatalf("legacy login must succeed: %v", err)
	}
	_, stored, err := users.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "$argon2id$") {
		t.Fatalf("password hash was not upgraded after login: %q", stored)
	}
	if !CheckPassword(stored, "legacy-login-pw") {
		t.Fatal("upgraded hash must still verify the same password")
	}
}
