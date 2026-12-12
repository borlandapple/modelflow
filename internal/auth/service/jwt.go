// Package service 实现 Auth 模块的令牌签发与登录编排。
package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	atypes "github.com/modelflow/modelflow/internal/auth/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// devJWTSecret 是开发兜底密钥，绝不可用于任何非 DevMode 场景。
// 装配层 auth.New 已在非 DevMode 时拒绝空 secret（L-2）；此常量仅服务于
// 显式开启 DevMode 的本地一键包/开发 compose，以及单元测试。
const devJWTSecret = "modelflow-dev-insecure-jwt-secret"

// TokenIssuer 签发/校验 HS256 JWT（stdlib 手写，无第三方依赖）。
type TokenIssuer struct {
	secret   []byte
	ttl      time.Duration
	issuer   string
	audience string
}

// defaultAudience 是 JWT 期望受众（F2-16）。签发时写入 aud，校验时要求匹配；
// 历史无 aud 的令牌仍兼容（Parse 中aud为空时放行），避免升级即把所有在线用户踢下线。
const defaultAudience = "modelflow-api"

func NewTokenIssuer(secret string, ttl time.Duration, issuer string) *TokenIssuer {
	if secret == "" {
		slog.Warn("auth: JWT secret not configured, using DEV fallback secret (never use in production)")
		secret = devJWTSecret
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if issuer == "" {
		issuer = "modelflow"
	}
	return &TokenIssuer{secret: []byte(secret), ttl: ttl, issuer: issuer, audience: defaultAudience}
}

// TTL 返回配置的令牌有效期（LoginResult.ExpiresIn 用）。
func (t *TokenIssuer) TTL() time.Duration { return t.ttl }

func (t *TokenIssuer) sign(payload []byte) string {
	mac := hmac.New(sha256.New, t.secret)
	mac.Write(payload)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Issue 生成 compact JWT，自动补齐 iat/exp/jti。
func (t *TokenIssuer) Issue(c *atypes.Claims) (string, error) {
	header, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		return "", fmt.Errorf("marshal jwt header: %w", err)
	}
	claims := *c
	claims.Issuer = t.issuer
	if claims.Audience == "" {
		claims.Audience = t.audience
	}
	now := time.Now()
	if claims.IssuedAt == 0 {
		claims.IssuedAt = now.Unix()
	}
	if claims.ExpiresAt == 0 {
		claims.ExpiresAt = now.Add(t.ttl).Unix()
	}
	if claims.ID == "" {
		claims.ID = idgen.New()
	}
	payload, err := json.Marshal(&claims)
	if err != nil {
		return "", fmt.Errorf("marshal jwt claims: %w", err)
	}
	p := base64.RawURLEncoding.EncodeToString(payload)
	return base64.RawURLEncoding.EncodeToString(header) + "." + p + "." + t.sign([]byte(p)), nil
}

// Parse 校验签名/过期/签发者并要求 iat 存在（吊销判定由 Verifier 用 tokens_valid_after 完成）。
func (t *TokenIssuer) Parse(token string) (*atypes.Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "malformed token", nil)
	}
	expected := t.sign([]byte(parts[1]))
	if !hmac.Equal([]byte(expected), []byte(parts[2])) {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "invalid token signature", nil)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "malformed token payload", nil)
	}
	var claims atypes.Claims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "malformed token claims", nil)
	}
	if claims.IssuedAt == 0 {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "token missing iat", nil)
	}
	if claims.ExpiresAt <= time.Now().Unix() {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "token expired", nil)
	}
	if t.issuer != "" && claims.Issuer != t.issuer {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "token issuer mismatch", nil)
	}
	// F2-16：aud 双向校验（兼容无 aud 的历史令牌）。
	if claims.Audience != "" && claims.Audience != t.audience {
		return nil, apperrors.New(apperrors.ErrUnauthorized, "token audience mismatch", nil)
	}
	return &claims, nil
}
