// Package auth wires together the Auth module components.
//
// 生产级：email/口令登录（Argon2id，兼容历史 bcrypt 并在登录时静默升级）
// + refresh token（轮换/重用检测）+ RBAC（iam_roles/permissions）+ API Key 校验
// + 多租户。gateway 通过 Verifier() 端口复用同一套认证逻辑，避免 import 环。
package auth

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/modelflow/modelflow/internal/auth/handler"
	"github.com/modelflow/modelflow/internal/auth/repository"
	"github.com/modelflow/modelflow/internal/auth/service"
	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/database"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
)

// Module is the fully assembled Auth module.
type Module struct {
	verifier *service.Verifier
	handler  *handler.Handler
	admin    *handler.AdminHandler
}

// validateAuthSecret 拦截空 JWT secret 的静默兜底（L-2）。
// 仅本地 DevMode（一键启动器/dev compose）允许使用 NewTokenIssuer 的硬编码
// 开发密钥；其余场景必须显式配置，否则任何人可伪造含 admin 权限的 JWT。
func validateAuthSecret(cfg *config.Config) error {
	if cfg.Auth.JWTSecret == "" && !cfg.Security.DevMode {
		return fmt.Errorf("auth.jwt_secret must be set unless security.dev_mode is true (refusing to use the insecure development signing key)")
	}
	return nil
}

// New creates the Auth module.
func New(db *database.DB, cfg *config.Config) (*Module, error) {
	if err := validateAuthSecret(cfg); err != nil {
		return nil, err
	}
	if err := service.ConfigureArgon2Params(service.Argon2Params{
		Memory:      uint32(cfg.Auth.PasswordArgon2MemoryKiB),
		Iterations:  uint32(cfg.Auth.PasswordArgon2Iterations),
		Parallelism: uint8(cfg.Auth.PasswordArgon2Parallelism),
		SaltLength:  16,
		KeyLength:   32,
	}); err != nil {
		return nil, fmt.Errorf("configure password hashing: %w", err)
	}

	users := repository.NewUserRepo(db)
	roles := repository.NewRoleRepo(db)
	apikeys := repository.NewAPIKeyRepo(db)
	tenants := repository.NewTenantRepo(db)
	refreshes := repository.NewRefreshRepo(db)

	tokens := service.NewTokenIssuer(cfg.Auth.JWTSecret, cfg.Auth.AccessTTL, cfg.Auth.Issuer)
	verifier := service.NewVerifier(tokens, users, roles, apikeys).SetDevMode(cfg.Security.DevMode)
	refreshSvc := service.NewRefreshService(tokens, refreshes, users, cfg.Auth.AccessTTL, cfg.Auth.RefreshTTL)
	login := service.NewLoginService(users, roles, refreshSvc)
	admin := service.NewAdminService(users, roles, apikeys, tenants, refreshes)

	slog.Info("auth module initialized",
		"admin_auth_enforced", cfg.Security.AdminAuthEnforced,
		"access_ttl", cfg.Auth.AccessTTL.String(), "refresh_ttl", cfg.Auth.RefreshTTL.String())

	h := handler.NewHandler(login, refreshSvc, admin)
	h.SetCookieConfig(handler.CookieConfig{
		Secure:   cfg.Auth.CookieSecure,
		SameSite: cfg.Auth.CookieSameSite,
		Domain:   cfg.Auth.CookieDomain,
	})
	h.SetRefreshTTL(cfg.Auth.RefreshTTL)

	return &Module{
		verifier: verifier,
		handler:  h,
		admin:    handler.NewAdminHandler(admin),
	}, nil
}

// Verifier returns the auth verifier for the Gateway chain (implements gwid.AuthVerifier).
func (m *Module) Verifier() gwid.AuthVerifier { return m.verifier }

// RegisterRoutes wires auth + admin routes onto an http.ServeMux.
// Authentication/authorization is enforced by the gateway NewAuth middleware.
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	// 公开：登录、刷新
	mux.Handle("POST /api/v1/auth/login", http.HandlerFunc(m.handler.Login))
	mux.Handle("POST /api/v1/auth/refresh", http.HandlerFunc(m.handler.Refresh))

	// 已认证即可（NewAuth 已保证登录）
	mux.Handle("GET /api/v1/auth/me", http.HandlerFunc(m.handler.Me))
	mux.Handle("POST /api/v1/auth/logout", http.HandlerFunc(m.handler.Logout))
	mux.Handle("POST /api/v1/auth/change-password", http.HandlerFunc(m.handler.ChangePassword))
	mux.Handle("GET /api/v1/permissions", http.HandlerFunc(m.admin.PermissionCatalog))

	// 用户管理（system:user:* 由 authz 表强制）
	mux.Handle("GET /api/v1/users", http.HandlerFunc(m.admin.ListUsers))
	mux.Handle("POST /api/v1/users", http.HandlerFunc(m.admin.CreateUser))
	mux.Handle("GET /api/v1/users/{id}", http.HandlerFunc(m.admin.GetUser))
	mux.Handle("PUT /api/v1/users/{id}", http.HandlerFunc(m.admin.UpdateUser))
	mux.Handle("DELETE /api/v1/users/{id}", http.HandlerFunc(m.admin.DeleteUser))
	mux.Handle("POST /api/v1/users/{id}/role", http.HandlerFunc(m.admin.AssignRole))
	mux.Handle("POST /api/v1/users/{id}/status", http.HandlerFunc(m.admin.SetStatus))
	mux.Handle("POST /api/v1/users/{id}/reset-password", http.HandlerFunc(m.admin.ResetPassword))

	// 角色管理
	mux.Handle("GET /api/v1/roles", http.HandlerFunc(m.admin.ListRoles))
	mux.Handle("POST /api/v1/roles", http.HandlerFunc(m.admin.CreateRole))
	mux.Handle("PUT /api/v1/roles/{id}", http.HandlerFunc(m.admin.UpdateRole))
	mux.Handle("DELETE /api/v1/roles/{id}", http.HandlerFunc(m.admin.DeleteRole))

	// API Key 管理（owner 归属 + 权限继承 + 独立启停）
	mux.Handle("GET /api/v1/api-keys", http.HandlerFunc(m.admin.ListAPIKeys))
	mux.Handle("POST /api/v1/api-keys", http.HandlerFunc(m.admin.CreateAPIKey))
	mux.Handle("POST /api/v1/api-keys/{id}/status", http.HandlerFunc(m.admin.SetKeyStatus))
	mux.Handle("DELETE /api/v1/api-keys/{id}", http.HandlerFunc(m.admin.RevokeAPIKey))
	// 永久删除仅用于已吊销 key 的清理；与吊销端点分开，避免误删在用凭据。
	mux.Handle("DELETE /api/v1/api-keys/{id}/permanent", http.HandlerFunc(m.admin.DeleteAPIKey))

	// 租户管理
	mux.Handle("GET /api/v1/tenants", http.HandlerFunc(m.admin.ListTenants))
	mux.Handle("POST /api/v1/tenants", http.HandlerFunc(m.admin.CreateTenant))

	slog.Info("auth routes registered")
}
