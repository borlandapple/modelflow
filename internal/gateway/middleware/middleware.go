// Package middleware provides HTTP middleware specific to the Gateway.
// Reuses common middleware from pkg/middleware and adds Gateway-specific ones.
package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	atypes "github.com/modelflow/modelflow/internal/auth/types"
	"github.com/modelflow/modelflow/internal/database"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/middleware"
	"github.com/modelflow/modelflow/pkg/response"
)

// ctxKey is the context key type to avoid collisions.
type ctxKey string

const (
	authCtxKey ctxKey = "mf_auth_context"
)

// --- Re-exports from pkg/middleware for convenience ---

var (
	WithRequestID = middleware.WithRequestID
	WithTraceID   = middleware.WithTraceID
	WithRecovery  = middleware.WithRecovery
	WithAccessLog = middleware.WithAccessLog
)

// WithCORS returns a CORS middleware with the given allowed origins.
func WithCORS(allowOrigins string) func(http.Handler) http.Handler {
	return middleware.WithCORS(allowOrigins)
}

// RequestIDFromContext extracts request ID from context.
func RequestIDFromContext(ctx context.Context) string {
	return middleware.RequestIDFromContext(ctx)
}

// TraceIDFromContext extracts trace ID from context.
func TraceIDFromContext(ctx context.Context) string {
	return middleware.TraceIDFromContext(ctx)
}

// --- Auth context accessors ---

// AuthContextFromContext returns the authenticated principal, or nil if unauthenticated.
func AuthContextFromContext(ctx context.Context) *gwid.AuthContext {
	v, _ := ctx.Value(authCtxKey).(*gwid.AuthContext)
	return v
}

// TenantIDFromContext returns the resolved tenant (empty if unauthenticated).
func TenantIDFromContext(ctx context.Context) string {
	if a := AuthContextFromContext(ctx); a != nil {
		return a.TenantID
	}
	return ""
}

// ResolveTenant 解析请求的有效租户：默认取认证主体租户；仅当主体持 tenant:switch
// 且显式传 ?tenant_id= 时覆盖（平台管理员跨租户管理）。无权限却传参 → 403。
// 未认证（dev enforced=false 场景）返回空串，由调用方决定兜底或报错。
func ResolveTenant(r *http.Request) (string, error) {
	a := AuthContextFromContext(r.Context())
	if a == nil {
		// 未认证：允许 ?tenant_id= 透传（dev 冒烟），否则空
		return r.URL.Query().Get("tenant_id"), nil
	}
	want := r.URL.Query().Get("tenant_id")
	if want == "" || want == a.TenantID {
		return a.TenantID, nil
	}
	if !atypes.HasPerm(a.Permissions, atypes.PermTenantSwitch) {
		return "", apperrors.New(apperrors.ErrForbidden, "tenant:switch required to target another tenant", nil)
	}
	return want, nil
}

// withRLSContext 把认证主体的租户信息写入 database 包的 RLS context。
// 平台管理员（持 tenant:switch）通过 ?tenant_id= 显式跨租户操作时，
// 同时使用 ResolveTenant 解析出的目标租户与平台作用域标记（后者仅在 RBAC 通过后设置）。
func withRLSContext(ctx context.Context, r *http.Request, authz *gwid.AuthContext) context.Context {
	tenantID := authz.TenantID
	// 目标租户由 ResolveTenant 统一解析（含 tenant:switch 校验），此处复用其判定结果：
	// 只有当请求显式指定不同租户且主体有 switch 权限时才视为平台作用域。
	if want := r.URL.Query().Get("tenant_id"); want != "" && want != authz.TenantID &&
		atypes.HasPerm(authz.Permissions, atypes.PermTenantSwitch) {
		tenantID = want
		ctx = database.WithPlatformScope(ctx)
	}
	return database.WithTenant(ctx, tenantID)
}

// APIKeyIDFromContext returns the API key id (empty for JWT or unauthenticated).
func APIKeyIDFromContext(ctx context.Context) string {
	if a := AuthContextFromContext(ctx); a != nil {
		return a.APIKeyID
	}
	return ""
}

// UserIDFromContext returns the user id (JWT subject or api-key bound user).
func UserIDFromContext(ctx context.Context) string {
	if a := AuthContextFromContext(ctx); a != nil {
		return a.UserID
	}
	return ""
}

// PermissionsFromContext returns the RBAC permission set.
func PermissionsFromContext(ctx context.Context) []string {
	if a := AuthContextFromContext(ctx); a != nil {
		return a.Permissions
	}
	return nil
}

// --- Rate Limiting (with idle bucket expiry) ---

// WithRateLimit is an in-memory token-bucket limiter per IP and per API Key.
// Idle buckets are swept periodically to bound memory.
func WithRateLimit(globalRPM, perKeyRPM int) func(http.Handler) http.Handler {
	type bucket struct {
		tokens    int
		lastCheck time.Time
		lastSeen  time.Time
	}
	var (
		mu        sync.Mutex
		ipLimits  = make(map[string]*bucket)
		keyLimits = make(map[string]*bucket)
	)

	sweep := func() {
		mu.Lock()
		defer mu.Unlock()
		cutoff := time.Now().Add(-10 * time.Minute)
		for k, b := range ipLimits {
			if b.lastSeen.Before(cutoff) {
				delete(ipLimits, k)
			}
		}
		for k, b := range keyLimits {
			if b.lastSeen.Before(cutoff) {
				delete(keyLimits, k)
			}
		}
	}
	go func() {
		for range time.Tick(5 * time.Minute) {
			sweep()
		}
	}()

	touch := func(m map[string]*bucket, key string, rate int) *bucket {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		b, ok := m[key]
		if !ok {
			b = &bucket{tokens: rate, lastCheck: now}
			m[key] = b
		}
		elapsed := now.Sub(b.lastCheck)
		if add := int(elapsed.Minutes() * float64(rate)); add > 0 {
			b.tokens += add
			if b.tokens > rate {
				b.tokens = rate
			}
			b.lastCheck = now
		}
		b.lastSeen = now
		return b
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ipBkt := touch(ipLimits, r.RemoteAddr, globalRPM)
			mu.Lock()
			ipExceeded := ipBkt.tokens <= 0
			if !ipExceeded {
				ipBkt.tokens--
			}
			mu.Unlock()
			if ipExceeded {
				w.Header().Set("Retry-After", "60")
				response.FailWithStatus(w, http.StatusTooManyRequests, "PROVIDER_RATE_LIMITED", "global rate limit exceeded")
				return
			}

			if keyID := APIKeyIDFromContext(r.Context()); keyID != "" {
				keyBkt := touch(keyLimits, keyID, perKeyRPM)
				mu.Lock()
				keyExceeded := keyBkt.tokens <= 0
				if !keyExceeded {
					keyBkt.tokens--
				}
				mu.Unlock()
				if keyExceeded {
					w.Header().Set("Retry-After", "60")
					response.FailWithStatus(w, http.StatusTooManyRequests, "PROVIDER_RATE_LIMITED", "API key rate limit exceeded")
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// --- AuthN + AuthZ middleware ---

// publicPaths 是免鉴权路径（精确匹配）。
var publicPaths = map[string]bool{
	"/api/v1/config/public": true,
	"/api/v1/auth/login":    true,
	"/api/v1/auth/refresh":  true,
	// P0-4：登出凭 refresh token（HttpOnly Cookie 或 JSON body）认证，
	// 不依赖 access token —— 否则 access token 过期时浏览器无法登出。
	"/api/v1/auth/logout": true,
}

// authzRule 描述一条 /api/v1 授权规则：method + 路径前缀 → 所需权限。
type authzRule struct {
	method string // 具体方法或 "*"
	prefix string
	suffix string // 可选：非空时要求 path 同时以此结尾（用于带动态 ID 的只读端点）
	perm   string // 空串表示仅需已认证
}

// authzTable 集中管理控制面 RBAC，避免逐 handler 分散判定。顺序敏感：先匹配者胜。
var authzTable = []authzRule{
	{method: "GET", prefix: "/api/v1/auth/me"},
	{method: "POST", prefix: "/api/v1/auth/logout"},
	{method: "POST", prefix: "/api/v1/auth/change-password"},
	{method: "GET", prefix: "/api/v1/permissions"},

	{method: "GET", prefix: "/api/v1/users", perm: atypes.PermUserRead},
	{method: "POST", prefix: "/api/v1/users", perm: atypes.PermUserWrite},
	{method: "PUT", prefix: "/api/v1/users", perm: atypes.PermUserWrite},
	{method: "DELETE", prefix: "/api/v1/users", perm: atypes.PermUserWrite},
	{method: "GET", prefix: "/api/v1/roles", perm: atypes.PermRoleRead},
	{method: "POST", prefix: "/api/v1/roles", perm: atypes.PermRoleWrite},
	{method: "PUT", prefix: "/api/v1/roles", perm: atypes.PermRoleWrite},
	{method: "DELETE", prefix: "/api/v1/roles", perm: atypes.PermRoleWrite},
	{method: "GET", prefix: "/api/v1/api-keys", perm: atypes.PermAPIKeyRead},
	{method: "POST", prefix: "/api/v1/api-keys", perm: atypes.PermAPIKeyWrite},
	{method: "DELETE", prefix: "/api/v1/api-keys", perm: atypes.PermAPIKeyWrite},
	{method: "GET", prefix: "/api/v1/tenants", perm: atypes.PermTenantRead},
	{method: "POST", prefix: "/api/v1/tenants", perm: atypes.PermTenantWrite},

	{method: "GET", prefix: "/api/v1/providers", perm: atypes.PermProviderRead},
	{method: "POST", prefix: "/api/v1/providers", perm: atypes.PermProviderWrite},
	{method: "PUT", prefix: "/api/v1/providers", perm: atypes.PermProviderWrite},
	{method: "DELETE", prefix: "/api/v1/providers", perm: atypes.PermProviderDelete},

	// specificity：更具体的规则必须排在通用规则之前（先匹配者胜，F2-13）。
	{method: "POST", prefix: "/api/v1/models/batch-delete", perm: atypes.PermModelDelete},
	{method: "GET", prefix: "/api/v1/models", perm: atypes.PermModelRead},
	{method: "POST", prefix: "/api/v1/models", perm: atypes.PermModelWrite},
	{method: "PUT", prefix: "/api/v1/models", perm: atypes.PermModelWrite},
	{method: "DELETE", prefix: "/api/v1/models", perm: atypes.PermModelDelete},

	{method: "GET", prefix: "/api/v1/routing", perm: atypes.PermRouterRead},
	{method: "POST", prefix: "/api/v1/routing", perm: atypes.PermRouterWrite},
	{method: "PUT", prefix: "/api/v1/routing", perm: atypes.PermRouterWrite},

	{method: "GET", prefix: "/api/v1/prompts", perm: atypes.PermPromptRead},
	// 只读语义的 POST 工具端点：validate 纯计算不落库，render 只渲染不落库；
	// 二者必须排在通用 POST /prompts 之前，避免被 prompt:write 吞掉。
	{method: "POST", prefix: "/api/v1/prompts/validate", perm: atypes.PermPromptRead},
	{method: "POST", prefix: "/api/v1/prompts/templates", suffix: "/render", perm: atypes.PermPromptRead},
	{method: "POST", prefix: "/api/v1/prompts", perm: atypes.PermPromptWrite},
	{method: "PUT", prefix: "/api/v1/prompts", perm: atypes.PermPromptWrite},

	{method: "GET", prefix: "/api/v1/quality", perm: atypes.PermQualityRead},
	{method: "POST", prefix: "/api/v1/quality/profiles/refresh", perm: atypes.PermQualityWrite},
	{method: "PUT", prefix: "/api/v1/quality/profiles/weights", perm: atypes.PermQualityWrite},
	{method: "GET", prefix: "/api/v1/sandbox/jobs", perm: atypes.PermSandboxRead},
	{method: "GET", prefix: "/api/v1/usage", perm: atypes.PermUsageRead},
	{method: "GET", prefix: "/api/v1/costs", perm: atypes.PermCostRead},
	{method: "GET", prefix: "/api/v1/budget", perm: atypes.PermBudgetRead},
	{method: "PUT", prefix: "/api/v1/budget", perm: atypes.PermBudgetWrite},

	{method: "GET", prefix: "/api/v1/audit/logs", perm: atypes.PermAuditRead},
	{method: "GET", prefix: "/api/v1/audit/stats", perm: atypes.PermAuditRead},
	{method: "POST", prefix: "/api/v1/audit/export", perm: atypes.PermAuditRead},

	{method: "GET", prefix: "/api/v1/alerts/rules", perm: atypes.PermAlertRead},
	{method: "GET", prefix: "/api/v1/alerts/events", perm: atypes.PermAlertRead},
	{method: "POST", prefix: "/api/v1/alerts/evaluate", perm: atypes.PermAlertWrite},
	{method: "POST", prefix: "/api/v1/alerts/rules", perm: atypes.PermAlertWrite},
	{method: "DELETE", prefix: "/api/v1/alerts/rules", perm: atypes.PermAlertWrite},
}

// requiredPermFor 返回 /api/v1 路径所需权限；(matched, perm)。
// F2-13：只在路径段边界匹配（相等或以 prefix+"/" 开头），删除原裸 HasPrefix，
// 避免 /models/batch-delete 之类被通用 /models 规则误判；更具体规则由 authzTable 顺序保证优先。
// suffix 非空时额外要求 path 以其结尾，用于 /templates/{id}/render 这类带动态段的只读端点。
func requiredPermFor(method, path string) (bool, string) {
	for _, rule := range authzTable {
		if rule.method != "*" && !strings.EqualFold(rule.method, method) {
			continue
		}
		if rule.suffix != "" && !strings.HasSuffix(path, rule.suffix) {
			continue
		}
		if path == rule.prefix || strings.HasPrefix(path, rule.prefix+"/") {
			return true, rule.perm
		}
	}
	return false, ""
}

// NewAuth 返回认证+授权中间件。verifier 解析 Bearer（JWT 或 mf_ API Key）为 AuthContext。
// enforced=false 时控制面鉴权降级为“有则验、无则放行”（仅开发）；数据面 /v1 始终强制校验。
func NewAuth(verifier gwid.AuthVerifier, enforced bool, auditors ...gwid.DenialAuditor) func(http.Handler) http.Handler {
	var auditor gwid.DenialAuditor
	if len(auditors) > 0 {
		auditor = auditors[0]
	}
	recordDenial := func(r *http.Request, reason string, isAPIKey bool) {
		if auditor == nil {
			return
		}
		ctx := r.Context()
		auditor.RecordDenial(ctx, r.Method, r.URL.Path, reason,
			middleware.RequestIDFromContext(ctx), middleware.TraceIDFromContext(ctx), isAPIKey)
	}
	isKeyCredential := func(r *http.Request) bool {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(auth, "Bearer mf_") {
			return true
		}
		// Anthropic 兼容：x-api-key 直接携带 API Key（mf_ 前缀）。
		return strings.HasPrefix(strings.TrimSpace(r.Header.Get("x-api-key")), "mf_")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path

			// 公开路径与非 API 路径（SPA 静态、/health、/ready）直接放行
			if publicPaths[path] || (!strings.HasPrefix(path, "/api/v1/") && !strings.HasPrefix(path, "/v1/")) {
				next.ServeHTTP(w, r)
				return
			}

			authz, err := authenticate(r, verifier)
			if err != nil {
				// 控制面在 enforced=false 时放行未认证请求（dev 冒烟）；数据面始终拒绝
				if !enforced && strings.HasPrefix(path, "/api/v1/") {
					next.ServeHTTP(w, r)
					return
				}
				recordDenial(r, err.Error(), isKeyCredential(r))
				response.Fail(w, err)
				return
			}
			ctx := context.WithValue(r.Context(), authCtxKey, authz)
			// 注入 RLS 租户上下文：后续 BeginTenantTx 自动读取，保证数据库层兜底隔离。
			ctx = withRLSContext(ctx, r, authz)

			// 数据面：要求 chat:execute 权限（API Key 权限 = owner 用户角色权限，实时解析）
			if strings.HasPrefix(path, "/v1/") {
				if !atypes.HasPerm(authz.Permissions, atypes.PermChatExecute) {
					recordDenial(r, "credential owner lacks chat:execute permission", authz.PrincipalType == "api_key")
					response.Fail(w, apperrors.New(apperrors.ErrForbidden,
						"credential owner lacks chat:execute permission", nil))
					return
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			// L-4：API Key 仅限数据面 /v1/**。用它访问控制面 /api/v1/** 时，
			// 权限继承 owner 全部角色（含 admin），一旦泄露等同管理员凭据泄露。
			// 管理后台始终用 JWT；此处对 api_key 主体一律拒绝（公开路径已在前面放行）。
			if authz.PrincipalType == "api_key" {
				recordDenial(r, "api_key cannot access control plane", true)
				response.Fail(w, apperrors.New(apperrors.ErrForbidden,
					"API keys are scoped to the data plane (/v1) only", nil))
				return
			}

			// 控制面：按 authz 表强制权限
			if matched, perm := requiredPermFor(r.Method, path); matched {
				if perm != "" && !atypes.HasPerm(authz.Permissions, perm) {
					recordDenial(r, "insufficient permission: "+perm, authz.PrincipalType == "api_key")
					response.Fail(w, apperrors.New(apperrors.ErrForbidden, "insufficient permission: "+perm, nil))
					return
				}
			} else if enforced && isControlWriteMethod(r.Method) {
				// 未在 authzTable 登记的写端点默认拒绝（F0-1）。
				// 防止新增管理端点漏挂权限码后退化为「只要登录就能写」；
				// 公开路径与数据面已在前面分支处理，此处仅覆盖 /api/v1。
				recordDenial(r, "unregistered write endpoint: "+path, isKeyCredential(r))
				response.Fail(w, apperrors.New(apperrors.ErrForbidden,
					"endpoint is not authorized: "+path, nil))
				return
			}

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// authenticate 从请求头解析凭据并交给 verifier。
// 支持两种形式：
//   - Authorization: Bearer <token>（OpenAI / 现有客户端）
//   - x-api-key: <token>（Anthropic Messages API 客户端，如 Claude Code）
//
// Bearer 优先；两者都不存在或 Bearer 格式错误时，回退到 x-api-key。
func authenticate(r *http.Request, verifier gwid.AuthVerifier) (*gwid.AuthContext, error) {
	if verifier == nil {
		return nil, apperrors.New(apperrors.ErrInternal, "auth verifier not configured", nil)
	}
	h := r.Header.Get("Authorization")
	if h != "" {
		parts := strings.SplitN(h, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
			return verifier.VerifyBearer(r.Context(), strings.TrimSpace(parts[1]))
		}
		return nil, apperrors.New(apperrors.ErrUnauthorized, "expected 'Authorization: Bearer <token>'", nil)
	}
	// Anthropic 兼容：x-api-key 头携带原始令牌。
	if key := strings.TrimSpace(r.Header.Get("x-api-key")); key != "" {
		return verifier.VerifyBearer(r.Context(), key)
	}
	return nil, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil)
}

// RequireAuth 是 /v1 handler 包装器（认证已在 NewAuth 完成，此处兜底）。
func RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if AuthContextFromContext(r.Context()) == nil {
			response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
			return
		}
		next(w, r)
	}
}

// isControlWriteMethod 判断控制面写方法。GET/HEAD/OPTIONS 为安全方法，其余默认视为写。
func isControlWriteMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// RequirePerm 供 handler 显式声明所需权限（读 AuthContext）。
func RequirePerm(r *http.Request, perm string) error {
	a := AuthContextFromContext(r.Context())
	if a == nil {
		return apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil)
	}
	if !atypes.HasPerm(a.Permissions, perm) {
		return apperrors.New(apperrors.ErrForbidden, "insufficient permission: "+perm, nil)
	}
	return nil
}

// --- Request body size limit (M-5) ---

// WithBodyLimit caps incoming request bodies at maxBytes. It is applied at the
// outermost edge of the gateway chain so it covers both the data plane (/v1/**)
// and the control plane (/api/v1/**). Oversized bodies are rejected with 413
// before any handler reads them into memory, preventing memory-exhaustion DoS.
//
// A non-positive maxBytes disables the limit (useful for tests / opt-out).
func WithBodyLimit(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if maxBytes <= 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Fast path: reject known oversized bodies before reading anything.
			if r.ContentLength > maxBytes {
				writeBodyTooLarge(w, r)
				return
			}
			// Hard cap for chunked bodies where ContentLength is unknown (-1).
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}

// writeBodyTooLarge writes a 413 in the format appropriate to the endpoint so
// OpenAI / Anthropic SDK clients can parse the error consistently.
func writeBodyTooLarge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusRequestEntityTooLarge)
	if strings.HasPrefix(r.URL.Path, "/v1/messages") {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type": "error",
			"error": map[string]any{
				"type":    "invalid_request_error",
				"message": "request body too large",
			},
		})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": "request body too large",
			"type":    "invalid_request_error",
			"param":   nil,
			"code":    "request_too_large",
		},
	})
}

// --- JSON helpers ---

// DecodeJSON decodes the request body as JSON into the given target.
func DecodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		slog.Warn("json decode failed", "error", err.Error(), "request_id", RequestIDFromContext(r.Context()))
		// A body that exceeded the outer MaxBytesReader cap maps to 413, not 400.
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return apperrors.New(apperrors.ErrRequestBodyTooLarge, "request body too large", err)
		}
		return apperrors.New(apperrors.ErrInvalidParam, fmt.Sprintf("invalid JSON: %v", err), err)
	}
	return nil
}
