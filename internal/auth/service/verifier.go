package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/modelflow/modelflow/internal/auth/repository"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// Verifier 把 Bearer 凭据解析为 gwid.AuthContext，供 gateway 与 admin 中间件共用。
// mf_ 前缀走 API Key（数据面），否则走 JWT（控制面）。
type Verifier struct {
	tokens  *TokenIssuer
	users   *repository.UserRepo
	roles   *repository.RoleRepo
	apikeys *repository.APIKeyRepo
	devMode bool // F0-3: 是否允许 seed 的开发 API Key 生效（生产必须 false）
}

func NewVerifier(tokens *TokenIssuer, users *repository.UserRepo, roles *repository.RoleRepo, apikeys *repository.APIKeyRepo) *Verifier {
	return &Verifier{tokens: tokens, users: users, roles: roles, apikeys: apikeys}
}

// SetDevMode 控制开发凭据是否可用。由 Auth 模块按 Security.DevMode 装配；
// 未设置时默认 false（生产安全优先），本地开发需显式开启。
func (v *Verifier) SetDevMode(enabled bool) *Verifier {
	v.devMode = enabled
	return v
}

// devKeyPrefix 是 seed 中公开披露的开发 Key 前缀。
// 该 Key 随标准迁移进入所有库，非开发模式必须拒绝，防止公开凭据进入生产（F0-3）。
const devKeyPrefix = "mf_dev_key"

// VerifyBearer 实现 gwid.AuthVerifier。
func (v *Verifier) VerifyBearer(ctx context.Context, rawToken string) (*gwid.AuthContext, error) {
	if rawToken == "" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "missing credential", nil)
	}
	if strings.HasPrefix(rawToken, "mf_") {
		return v.verifyAPIKey(ctx, rawToken)
	}
	return v.verifyJWT(ctx, rawToken)
}

func (v *Verifier) verifyJWT(ctx context.Context, raw string) (*gwid.AuthContext, error) {
	claims, err := v.tokens.Parse(raw)
	if err != nil {
		return nil, err
	}
	user, _, err := v.users.GetByID(ctx, claims.Subject)
	if err != nil {
		return nil, err
	}
	if user == nil || user.Status != "active" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "account unavailable", nil)
	}
	// F2-16：claim 的 tenant 与 DB 不一致记安全告警（授权始终以 DB 的 user.TenantID 为准）。
	if claims.TenantID != "" && claims.TenantID != user.TenantID {
		slog.Warn("JWT tenant claim mismatch; using database tenant",
			"subject", claims.Subject, "claim_tenant", claims.TenantID, "db_tenant", user.TenantID)
	}
	// 吊销：签发时间早于 tokens_valid_after 的旧令牌一律拒绝
	if claims.IssuedAt < user.TokensValidAfter.Unix() {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "token revoked", nil)
	}
	perms, err := v.roles.PermissionsFor(ctx, user.RoleID)
	if err != nil {
		return nil, err
	}
	return &gwid.AuthContext{
		PrincipalType:   "user",
		UserID:          user.ID,
		TenantID:        user.TenantID,
		RoleID:          user.RoleID,
		AuthType:        "jwt",
		Permissions:     perms,
		IsPlatformAdmin: isWildcard(perms),
	}, nil
}

// verifyAPIKey 校验数据面 Key。治理模型：key 是 owner 用户的凭据——
// 权限实时继承 owner 的角色（改角色即影响 key），owner 被禁用/删除则 key 立即失效。
func (v *Verifier) verifyAPIKey(ctx context.Context, raw string) (*gwid.AuthContext, error) {
	rec, err := v.apikeys.ValidateHash(ctx, raw)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "invalid api key", nil)
	}
	// F0-3: seed 的开发 Key 仅在显式 DevMode 下可用。
	if !v.devMode && strings.HasPrefix(rec.KeyPrefix, devKeyPrefix) {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "development api key is disabled", nil)
	}
	owner, _, err := v.users.GetByID(ctx, rec.UserID)
	if err != nil {
		return nil, err
	}
	if owner == nil || owner.Status != "active" {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "api key owner unavailable", nil)
	}
	perms, err := v.roles.PermissionsFor(ctx, owner.RoleID)
	if err != nil {
		return nil, err
	}
	v.apikeys.TouchLastUsed(ctx, rec.ID) // best-effort，忽略错误
	return &gwid.AuthContext{
		PrincipalType:   "api_key",
		UserID:          owner.ID,
		TenantID:        owner.TenantID, // 租户以 owner 为准（key 表 tenant_id 保存时已对齐）
		RoleID:          owner.RoleID,
		APIKeyID:        rec.ID,
		AuthType:        "api_key",
		Permissions:     perms,
		IsPlatformAdmin: isWildcard(perms),
	}, nil
}

func isWildcard(perms []string) bool {
	for _, p := range perms {
		if p == "*" {
			return true
		}
	}
	return false
}

var _ gwid.AuthVerifier = (*Verifier)(nil)
