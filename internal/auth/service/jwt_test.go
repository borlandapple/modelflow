package service

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	atypes "github.com/modelflow/modelflow/internal/auth/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

func newIssuer(secret string) *TokenIssuer {
	return NewTokenIssuer(secret, time.Hour, "modelflow")
}

func sampleClaims() *atypes.Claims {
	return &atypes.Claims{Subject: "u1", TenantID: "t1", Email: "a@b.c", Role: "admin"}
}

func TestJWTRoundTrip(t *testing.T) {
	iss := newIssuer("s3cret")
	token, err := iss.Issue(sampleClaims())
	if err != nil {
		t.Fatal(err)
	}
	claims, err := iss.Parse(token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.Subject != "u1" || claims.Email != "a@b.c" || claims.Role != "admin" {
		t.Errorf("claims = %+v", claims)
	}
	if claims.Issuer != "modelflow" {
		t.Errorf("issuer = %s", claims.Issuer)
	}
	if claims.ExpiresAt <= time.Now().Unix() {
		t.Error("exp should be in the future")
	}
}

func TestJWTTampered(t *testing.T) {
	iss := newIssuer("s3cret")
	token, _ := iss.Issue(sampleClaims())
	parts := strings.Split(token, ".")

	// 篡改 payload
	mutated := parts[0] + "." + parts[1] + "x" + "." + parts[2]
	if _, err := iss.Parse(mutated); err == nil {
		t.Error("tampered payload accepted")
	}
	// 篡改签名：确保替换字符与原文不同，否则 1/64 概率末尾本来就是 "A" 导致误报。
	lastChar := "A"
	if parts[2][len(parts[2])-1] == 'A' {
		lastChar = "B"
	}
	mutated = parts[0] + "." + parts[1] + "." + parts[2][:len(parts[2])-1] + lastChar
	if _, err := iss.Parse(mutated); err == nil {
		t.Error("tampered signature accepted")
	}
	// 错误密钥
	other := newIssuer("other-secret")
	if _, err := other.Parse(token); err == nil {
		t.Error("wrong secret accepted")
	}
	// 非三段
	if _, err := iss.Parse("a.b"); err == nil {
		t.Error("malformed token accepted")
	}
}

func TestJWTExpired(t *testing.T) {
	iss := newIssuer("s3cret")
	c := sampleClaims()
	c.ExpiresAt = time.Now().Add(-time.Minute).Unix()
	token, err := iss.Issue(c)
	if err != nil {
		t.Fatal(err)
	}
	_, err = iss.Parse(token)
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrUnauthorized {
		t.Errorf("expired token: err = %v", err)
	}
}

func TestDevFallbackSecret(t *testing.T) {
	iss := NewTokenIssuer("", 0, "")
	if string(iss.secret) != devJWTSecret {
		t.Error("empty secret should fall back to dev constant")
	}
	if iss.ttl != 24*time.Hour {
		t.Errorf("ttl = %v, want 24h default", iss.ttl)
	}
	if iss.issuer != "modelflow" {
		t.Errorf("issuer = %s", iss.issuer)
	}
	token, err := iss.Issue(sampleClaims())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := iss.Parse(token); err != nil {
		t.Errorf("fallback issuer roundtrip: %v", err)
	}
}

// F2-16：签发写入 aud，校验拒绝错误的 aud，兼容无 aud 的历史令牌。
func TestJWTAudienceValidation(t *testing.T) {
	iss := newIssuer("aud-secret")
	token, err := iss.Issue(sampleClaims())
	if err != nil {
		t.Fatal(err)
	}
	// 正常签发的令牌带默认 aud，可解析。
	claims, err := iss.Parse(token)
	if err != nil {
		t.Fatalf("parse signed token: %v", err)
	}
	if claims.Audience != defaultAudience {
		t.Errorf("aud = %q, want %q", claims.Audience, defaultAudience)
	}

	// 手工构造 aud 不匹配的令牌（同 secret 重签，模拟错误受众）。
	bad := sampleClaims()
	bad.Audience = "other-service"
	payload, _ := json.Marshal(bad)
	p := base64.RawURLEncoding.EncodeToString(payload)
	h, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	badToken := base64.RawURLEncoding.EncodeToString(h) + "." + p + "." + iss.sign([]byte(p))
	if _, err := iss.Parse(badToken); err == nil {
		t.Error("audience mismatch should be rejected")
	}

	// 无 aud 的历史令牌仍兼容：清空 aud 并补齐 iat/exp 后重签（Issue 会自动补这些，此处手工模拟）。
	legacy := sampleClaims()
	legacy.Audience = ""
	legacy.IssuedAt = time.Now().Unix()
	legacy.ExpiresAt = time.Now().Add(time.Hour).Unix()
	legacy.Issuer = "modelflow"
	lp, _ := json.Marshal(legacy)
	lpEnc := base64.RawURLEncoding.EncodeToString(lp)
	legacyToken := base64.RawURLEncoding.EncodeToString(h) + "." + lpEnc + "." + iss.sign([]byte(lpEnc))
	if _, err := iss.Parse(legacyToken); err != nil {
		t.Errorf("legacy token without aud should still parse: %v", err)
	}
}
