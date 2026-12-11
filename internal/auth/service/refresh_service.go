package service

import (
	"context"
	"time"

	"github.com/modelflow/modelflow/internal/auth/repository"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// RefreshService 编排 access+refresh 令牌对、轮换与重用检测。
type RefreshService struct {
	tokens     *TokenIssuer
	refreshes  *repository.RefreshRepo
	users      *repository.UserRepo
	accessTTL  time.Duration
	refreshTTL time.Duration
}

func NewRefreshService(tokens *TokenIssuer, refreshes *repository.RefreshRepo, users *repository.UserRepo,
	accessTTL, refreshTTL time.Duration) *RefreshService {
	if accessTTL <= 0 {
		accessTTL = 24 * time.Hour
	}
	if refreshTTL <= 0 {
		refreshTTL = 720 * time.Hour
	}
	return &RefreshService{tokens: tokens, refreshes: refreshes, users: users,
		accessTTL: accessTTL, refreshTTL: refreshTTL}
}

func accessClaims(u *atypes.User) *atypes.Claims {
	return &atypes.Claims{
		Subject:  u.ID,
		TenantID: u.TenantID,
		Email:    u.Email,
		Role:     u.Role,
		RoleID:   u.RoleID,
	}
}

// IssuePair 为用户签发 access+refresh（新 family）。
func (s *RefreshService) IssuePair(ctx context.Context, u *atypes.User) (*atypes.LoginResult, error) {
	access, err := s.tokens.Issue(accessClaims(u))
	if err != nil {
		return nil, err
	}
	refreshPlain, err := repository.GenerateRefreshPlaintext()
	if err != nil {
		return nil, err
	}
	familyID := repository.NewFamilyID()
	if _, err := s.refreshes.Issue(ctx, u.ID, familyID,
		repository.HashKey(refreshPlain), time.Now().Add(s.refreshTTL)); err != nil {
		return nil, err
	}
	return &atypes.LoginResult{
		AccessToken:      access,
		TokenType:        "bearer",
		ExpiresIn:        int64(s.accessTTL.Seconds()),
		RefreshToken:     refreshPlain,
		RefreshExpiresIn: int64(s.refreshTTL.Seconds()),
		User:             u.View(),
	}, nil
}

// Refresh 校验并轮换刷新令牌；重用已轮换令牌会吊销整族并强制全局下线。
func (s *RefreshService) Refresh(ctx context.Context, rawRefresh string) (*atypes.LoginResult, error) {
	rec, err := s.refreshes.GetByHash(ctx, repository.HashKey(rawRefresh))
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "invalid refresh token", nil)
	}
	switch rec.Status {
	case "rotated":
		// 重用检测：吊销整个族 + 令该用户所有 access token 失效
		_ = s.refreshes.RevokeFamily(ctx, rec.FamilyID)
		_ = s.users.BumpTokensValidAfter(ctx, rec.UserID)
		return nil, apperrors.New(apperrors.ErrUnauthorized, "refresh token reuse detected, session revoked", nil)
	case "revoked":
		return nil, apperrors.New(apperrors.ErrUnauthorized, "refresh token revoked", nil)
	}
	if rec.ExpiresAt.Before(time.Now()) {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "refresh token expired", nil)
	}

	u, _, err := s.users.GetByID(ctx, rec.UserID)
	if err != nil {
		return nil, err
	}
	if u == nil || u.Status != "active" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "account unavailable", nil)
	}

	access, err := s.tokens.Issue(accessClaims(u))
	if err != nil {
		return nil, err
	}
	newRefresh, err := repository.GenerateRefreshPlaintext()
	if err != nil {
		return nil, err
	}
	newID, err := s.refreshes.Issue(ctx, u.ID, rec.FamilyID,
		repository.HashKey(newRefresh), time.Now().Add(s.refreshTTL))
	if err != nil {
		return nil, err
	}
	if err := s.refreshes.MarkRotated(ctx, rec.ID, newID); err != nil {
		return nil, err
	}
	return &atypes.LoginResult{
		AccessToken:      access,
		TokenType:        "bearer",
		ExpiresIn:        int64(s.accessTTL.Seconds()),
		RefreshToken:     newRefresh,
		RefreshExpiresIn: int64(s.refreshTTL.Seconds()),
		User:             u.View(),
	}, nil
}

// Logout 吊销呈现的刷新令牌所属族（单设备登出，不影响 access token 自然过期）。
func (s *RefreshService) Logout(ctx context.Context, rawRefresh string) error {
	rec, err := s.refreshes.GetByHash(ctx, repository.HashKey(rawRefresh))
	if err != nil || rec == nil {
		return nil // 幂等：无效令牌视为已登出
	}
	return s.refreshes.RevokeFamily(ctx, rec.FamilyID)
}
