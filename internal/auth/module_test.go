package auth

import (
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/config"
)

// TestValidateAuthSecret 覆盖 L-2：非 DevMode 时空 JWT secret 必须拒绝，
// 防止静默使用硬编码开发密钥导致任意用户可伪造 admin JWT；DevMode 下的
// 一键包/开发 compose 仍允许兜底。
func TestValidateAuthSecret(t *testing.T) {
	cases := []struct {
		name     string
		secret   string
		devMode  bool
		wantErr  bool
		wantText string
	}{
		{name: "empty secret without dev mode is rejected", secret: "", devMode: false, wantErr: true, wantText: "jwt_secret must be set"},
		{name: "empty secret with dev mode is allowed", secret: "", devMode: true, wantErr: false},
		{name: "explicit secret is allowed", secret: strings.Repeat("k", 32), devMode: false, wantErr: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{
				Auth:     config.AuthConfig{JWTSecret: tc.secret},
				Security: config.SecurityConfig{DevMode: tc.devMode},
			}
			err := validateAuthSecret(cfg)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), tc.wantText) {
					t.Fatalf("err = %v, want containing %q", err, tc.wantText)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
