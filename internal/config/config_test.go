package config

import (
	"os"
	"strings"
	"testing"
)

// setEnv 设置环境变量并在测试结束时恢复。
func setEnv(t *testing.T, key, value string) {
	t.Helper()
	old, had := os.LookupEnv(key)
	if value == "" {
		_ = os.Unsetenv(key)
	} else {
		_ = os.Setenv(key, value)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

func TestValidateRejectsWeakKeysAndProductionDevMode(t *testing.T) {
	validKey := strings.Repeat("k", 32)
	validMaster := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" // 32 bytes base64

	cases := []struct {
		name    string
		cfg     Config
		goEnv   string
		wantErr string
	}{
		{
			name: "non-production accepts empty optional keys",
			cfg:  Config{Server: ServerConfig{Addr: ":8080"}},
		},
		{
			name:    "short jwt secret rejected",
			cfg:     Config{Server: ServerConfig{Addr: ":8080"}, Auth: AuthConfig{JWTSecret: "short"}},
			wantErr: "at least 32 bytes",
		},
		{
			name:    "malformed master key rejected",
			cfg:     Config{Server: ServerConfig{Addr: ":8080"}, Crypto: CryptoConfig{MasterKey: "not-base64!"}},
			wantErr: "base64 of exactly 32 bytes",
		},
		{
			name: "production requires admin auth enforced",
			cfg: Config{
				Server:   ServerConfig{Addr: ":8080"},
				Auth:     AuthConfig{JWTSecret: validKey},
				Crypto:   CryptoConfig{MasterKey: validMaster},
				Database: DatabaseConfig{Password: "pw"},
				Security: SecurityConfig{AdminAuthEnforced: false},
			},
			goEnv:   "production",
			wantErr: "admin_auth_enforced must be true",
		},
		{
			name: "production rejects dev mode",
			cfg: Config{
				Server:   ServerConfig{Addr: ":8080"},
				Auth:     AuthConfig{JWTSecret: validKey},
				Crypto:   CryptoConfig{MasterKey: validMaster},
				Database: DatabaseConfig{Password: "pw"},
				Security: SecurityConfig{AdminAuthEnforced: true, DevMode: true},
			},
			goEnv:   "production",
			wantErr: "dev_mode must be false",
		},
		{
			name: "production rejects wildcard CORS",
			cfg: Config{
				Server:   ServerConfig{Addr: ":8080"},
				Auth:     AuthConfig{JWTSecret: validKey},
				Crypto:   CryptoConfig{MasterKey: validMaster},
				Database: DatabaseConfig{Password: "pw"},
				Security: SecurityConfig{AdminAuthEnforced: true, DevMode: false, CORSAllowOrigins: "*"},
			},
			goEnv:   "production",
			wantErr: "cors_allow_origins must be an explicit origin list",
		},
		{
			name: "production with strong config passes",
			cfg: Config{
				Server:   ServerConfig{Addr: ":8080"},
				Auth:     AuthConfig{JWTSecret: validKey},
				Crypto:   CryptoConfig{MasterKey: validMaster},
				Database: DatabaseConfig{Password: "pw"},
				Security: SecurityConfig{AdminAuthEnforced: true, DevMode: false, CORSAllowOrigins: "https://app.example.com"},
			},
			goEnv: "production",
		},
		{
			// L-3：生产启用 metrics 但无 token → 默认公开泄露业务信息。
			name: "production rejects open metrics without token",
			cfg: Config{
				Server:        ServerConfig{Addr: ":8080"},
				Auth:          AuthConfig{JWTSecret: validKey},
				Crypto:        CryptoConfig{MasterKey: validMaster},
				Database:      DatabaseConfig{Password: "pw"},
				Security:      SecurityConfig{AdminAuthEnforced: true, DevMode: false, CORSAllowOrigins: "https://app.example.com"},
				Observability: ObservabilityConfig{MetricsEnabled: true, MetricsPath: "/metrics"},
			},
			goEnv:   "production",
			wantErr: "metrics_token must be set",
		},
		{
			name: "production accepts metrics with token",
			cfg: Config{
				Server:        ServerConfig{Addr: ":8080"},
				Auth:          AuthConfig{JWTSecret: validKey},
				Crypto:        CryptoConfig{MasterKey: validMaster},
				Database:      DatabaseConfig{Password: "pw"},
				Security:      SecurityConfig{AdminAuthEnforced: true, DevMode: false, CORSAllowOrigins: "https://app.example.com"},
				Observability: ObservabilityConfig{MetricsEnabled: true, MetricsPath: "/metrics", MetricsToken: "a-strong-random-token"},
			},
			goEnv: "production",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setEnv(t, "GO_ENV", tc.goEnv)
			err := validate(&tc.cfg)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}
