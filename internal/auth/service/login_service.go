package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/modelflow/modelflow/internal/auth/repository"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// LoginService 编排凭据校验与 access+refresh 令牌签发。
type LoginService struct {
	users   *repository.UserRepo
	roles   *repository.RoleRepo
	refresh *RefreshService
	guard   *loginGuard // L-5：按账号失败计数与指数退避锁定
}

func NewLoginService(users *repository.UserRepo, roles *repository.RoleRepo, refresh *RefreshService) *LoginService {
	return &LoginService{users: users, roles: roles, refresh: refresh, guard: newLoginGuard()}
}

// Login 校验 email/口令，签发 access+refresh。失败一律统一 UNAUTHORIZED（不泄露原因）。
func (s *LoginService) Login(ctx context.Context, email, password string) (*atypes.LoginResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "email and password are required", nil)
	}

	// L-5：先检查该账号是否处于退避锁定。文案保持中立，避免账号枚举。
	if locked, remaining := s.guard.check(email); locked {
		slog.Warn("login throttled by per-account backoff", "email", email, "remaining", remaining.String())
		return nil, apperrors.New(apperrors.ErrLoginThrottled,
			"too many failed login attempts, please retry later", nil)
	}

	user, hash, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("login lookup: %w", err)
	}
	if user == nil || user.Status != "active" {
		s.guard.recordFailure(email)
		slog.Warn("failed login attempt", "email", email, "found", user != nil)
		return nil, apperrors.New(apperrors.ErrUnauthorized, "invalid email or password", nil)
	}
	ok, upgraded := VerifyPassword(hash, password)
	if !ok {
		s.guard.recordFailure(email)
		slog.Warn("failed login attempt", "email", email, "found", true)
		return nil, apperrors.New(apperrors.ErrUnauthorized, "invalid email or password", nil)
	}
	// 口令校验通过：清零该账号的失败计数（含历史 bcrypt 升级成功场景）。
	s.guard.recordSuccess(email)
	// 历史 bcrypt / 旧参数 Argon2id 校验成功后静默升级；写库失败不阻断登录。
	if upgraded != "" {
		if err := s.users.SetPasswordHash(ctx, user.ID, upgraded); err != nil {
			slog.Warn("password hash upgrade failed", "user_id", user.ID, "error", err)
		} else {
			slog.Info("password hash upgraded", "user_id", user.ID, "algorithm", "argon2id")
		}
	}

	result, err := s.refresh.IssuePair(ctx, user)
	if err != nil {
		return nil, err
	}

	s.users.TouchLastLogin(ctx, user.ID)
	slog.Info("user logged in", "user_id", user.ID, "role", user.Role)
	return result, nil
}

// Me 返回当前用户视图 + 其角色权限（重读库以反映角色变化）。
func (s *LoginService) Me(ctx context.Context, claims *atypes.Claims) (map[string]any, error) {
	if claims == nil {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "no identity in context", nil)
	}
	user, _, err := s.users.GetByID(ctx, claims.Subject)
	if err != nil {
		return nil, fmt.Errorf("me lookup: %w", err)
	}
	if user == nil || user.Status != "active" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "account unavailable", nil)
	}
	perms, _ := s.roles.PermissionsFor(ctx, user.RoleID)
	return map[string]any{
		"user":        user.View(),
		"permissions": perms,
	}, nil
}

// ListUsers 返回用户列表（只读）。
func (s *LoginService) ListUsers(ctx context.Context, tenantID string) ([]*atypes.UserView, error) {
	list, err := s.users.ListByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*atypes.UserView, 0, len(list))
	for _, u := range list {
		out = append(out, u.View())
	}
	return out, nil
}
