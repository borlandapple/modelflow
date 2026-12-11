// Package types 定义审计事件领域类型、事件码与请求到事件的推断规则。
package types

import (
	"context"
	"encoding/json"
	"strings"
)

// ActorType 对应 audit_logs.actor_type 的 CHECK 约束。
const (
	ActorUser   = "USER"
	ActorAPIKey = "API_KEY"
	ActorSystem = "SYSTEM"
	ActorWorker = "WORKER"
)

// Result 对应 audit_logs.result 的 CHECK 约束。
const (
	ResultSuccess = "SUCCESS"
	ResultFailed  = "FAILED"
	ResultDenied  = "DENIED"
)

// 分类。
const (
	CategoryAuth     = "AUTH"
	CategoryRBAC     = "RBAC"
	CategoryProvider = "PROVIDER"
	CategoryModel    = "MODEL"
	CategoryRouter   = "ROUTER"
	CategoryPrompt   = "PROMPT"
	CategoryBudget   = "BUDGET"
	CategoryCost     = "COST"
	CategoryQuality  = "QUALITY"
	CategoryData     = "DATA"
	CategoryAudit    = "AUDIT"
	CategorySystem   = "SYSTEM"
)

// 严重度。
const (
	SeverityLow      = "LOW"
	SeverityInfo     = "INFO"
	SeverityMedium   = "MEDIUM"
	SeverityHigh     = "HIGH"
	SeverityCritical = "CRITICAL"
)

// 事件码（对齐 docs/10-security/07 第 7 节；本项目已落地的操作取对应子集）。
const (
	EventLoginSuccess       = "AUTH_LOGIN_SUCCESS"
	EventLoginFailure       = "AUTH_LOGIN_FAILURE"
	EventLogout             = "AUTH_LOGOUT"
	EventRefreshRotated     = "AUTH_REFRESH_ROTATED"
	EventPasswordChanged    = "AUTH_PASSWORD_CHANGED"
	EventAPIKeyAuthFailure  = "AUTH_API_KEY_FAILURE"
	EventAccessDenied       = "RBAC_ACCESS_DENIED"
	EventCrossTenantDenied  = "RBAC_CROSS_TENANT_DENIED"

	EventUserCreated       = "USER_CREATED"
	EventUserUpdated       = "USER_UPDATED"
	EventUserDeleted       = "USER_DELETED"
	EventUserStatusChanged = "USER_STATUS_CHANGED"
	EventUserPasswordReset = "USER_PASSWORD_RESET"
	EventRoleCreated       = "RBAC_ROLE_CREATED"
	EventRoleUpdated       = "RBAC_ROLE_UPDATED"
	EventRoleDeleted       = "RBAC_ROLE_DELETED"
	EventRoleAssigned      = "RBAC_ROLE_ASSIGNED"
	EventPermissionChanged = "RBAC_PERMISSION_CHANGED"
	EventAPIKeyCreated     = "APIKEY_CREATED"
	EventAPIKeyRevoked     = "APIKEY_REVOKED"
	EventAPIKeyDeleted     = "APIKEY_DELETED"
	EventAPIKeyStatus      = "APIKEY_STATUS_CHANGED"
	EventTenantCreated     = "TENANT_CREATED"

	EventProviderCreated = "PROVIDER_CREATED"
	EventProviderUpdated = "PROVIDER_UPDATED"
	EventProviderDeleted = "PROVIDER_DELETED"
	EventProviderToggled = "PROVIDER_DISABLED"
	EventProviderTested  = "PROVIDER_CONNECTION_TESTED"
	EventModelCreated    = "MODEL_CREATED"
	EventModelUpdated    = "MODEL_CAPABILITY_UPDATED"
	EventModelDeleted    = "MODEL_DELETED"
	EventModelSynced     = "MODEL_SYNCED"
	EventRouterUpdated   = "ROUTER_WEIGHT_UPDATED"
	EventBudgetUpdated   = "BUDGET_LIMIT_UPDATED"
	EventPriceUpdated    = "PRICE_VERSION_UPDATED"

	EventUserListViewed   = "USER_LIST_VIEWED"
	EventAPIKeyListViewed = "APIKEY_LIST_VIEWED"
	EventAuditLogsViewed  = "AUDIT_LOGS_VIEWED"
	EventAuditExport      = "AUDIT_LOG_EXPORTED"
	EventEndpointAccessed = "ENDPOINT_ACCESSED"
)

// Event 是一条审计记录。JSON tag 与 API 响应字段一致（snake_case）。
type Event struct {
	ID             string          `json:"id"`
	TenantID       string          `json:"tenant_id,omitempty"`
	ActorUserID    string          `json:"actor_user_id,omitempty"`
	ActorAPIKeyID  string          `json:"actor_api_key_id,omitempty"`
	ActorType      string          `json:"actor_type"`
	ActorEmail     string          `json:"actor_email,omitempty"`
	EventCode      string          `json:"event_code"`
	Category       string          `json:"category"`
	Severity       string          `json:"severity"`
	Action         string          `json:"action"`
	ResourceType   string          `json:"resource_type"`
	ResourceID     string          `json:"resource_id,omitempty"`
	RequestID      string          `json:"request_id,omitempty"`
	TraceID        string          `json:"trace_id,omitempty"`
	SourceIP       string          `json:"source_ip,omitempty"`
	UserAgent      string          `json:"user_agent,omitempty"`
	Result         string          `json:"result"`
	StatusCode     int             `json:"status_code,omitempty"`
	ReasonCode     string          `json:"reason_code,omitempty"`
	Description    string          `json:"description,omitempty"`
	BeforeData     json.RawMessage `json:"before_data,omitempty"`
	AfterData      json.RawMessage `json:"after_data,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	EventHash      []byte          `json:"event_hash,omitempty"`
	PreviousHash   []byte          `json:"previous_hash,omitempty"`
	OccurredAt     string          `json:"occurred_at"`
	CreatedAt      string          `json:"created_at"`
}

// HashPayload 返回参与事件哈希计算的规范化载荷（不含哈希字段与时间戳，
// 保证同一事件在任何节点计算一致）。P1 哈希链在此基础上拼接 previous_hash。
func (e *Event) HashPayload() []byte {
	p := struct {
		EventCode    string          `json:"event_code"`
		Category     string          `json:"category"`
		Severity     string          `json:"severity"`
		Action       string          `json:"action"`
		ActorType    string          `json:"actor_type"`
		ActorUserID  string          `json:"actor_user_id"`
		ActorEmail   string          `json:"actor_email"`
		TenantID     string          `json:"tenant_id"`
		ResourceType string          `json:"resource_type"`
		ResourceID   string          `json:"resource_id"`
		RequestID    string          `json:"request_id"`
		TraceID      string          `json:"trace_id"`
		SourceIP     string          `json:"source_ip"`
		UserAgent    string          `json:"user_agent"`
		Result       string          `json:"result"`
		StatusCode   int             `json:"status_code"`
		ReasonCode   string          `json:"reason_code"`
		Description  string          `json:"description"`
		BeforeData   json.RawMessage `json:"before_data,omitempty"`
		AfterData    json.RawMessage `json:"after_data,omitempty"`
		Metadata     json.RawMessage `json:"metadata,omitempty"`
	}{
		EventCode: e.EventCode, Category: e.Category, Severity: e.Severity,
		Action: e.Action, ActorType: e.ActorType, ActorUserID: e.ActorUserID,
		ActorEmail: e.ActorEmail, TenantID: e.TenantID,
		ResourceType: e.ResourceType, ResourceID: e.ResourceID,
		RequestID: e.RequestID, TraceID: e.TraceID, SourceIP: e.SourceIP,
		UserAgent: e.UserAgent, Result: e.Result, StatusCode: e.StatusCode,
		ReasonCode: e.ReasonCode, Description: e.Description,
		BeforeData: e.BeforeData, AfterData: e.AfterData, Metadata: e.Metadata,
	}
	b, _ := json.Marshal(p)
	return b
}

// Meta 是请求级审计元数据。中间件创建并放入 context，handler 可补充高价值字段
// （如登录用户 ID、操作前后的脱敏快照），中间件在响应完成后统一落库。
type Meta struct {
	TenantID      string // 公开端点（登录）成功后回填，供审计按租户归档
	ActorUserID   string
	ActorAPIKeyID string
	ActorType     string
	ActorEmail    string
	ResourceID    string
	ResourceType  string
	EventCode     string
	Category      string
	Severity      string
	ReasonCode    string
	Description   string
	Before        any
	After         any
	Metadata      any
	Result        string // 非空时覆盖按 HTTP 状态码推断的结果
	Skip          bool   // handler 已自行写入完整事件时跳过通用记录
}

type metaCtxKey struct{}

// WithMeta 把审计元数据注入请求上下文。
func WithMeta(ctx context.Context, m *Meta) context.Context {
	return context.WithValue(ctx, metaCtxKey{}, m)
}

// MetaFrom 取请求上下文中的审计元数据（不存在时返回 nil）。
func MetaFrom(ctx context.Context) *Meta {
	m, _ := ctx.Value(metaCtxKey{}).(*Meta)
	return m
}

// Enrich 便捷函数：向请求上下文中的审计元数据补充字段（无 Meta 时静默忽略）。
func Enrich(ctx context.Context, fn func(*Meta)) {
	if m := MetaFrom(ctx); m != nil {
		fn(m)
	}
}

// routeRule 把一条 HTTP 路由映射为业务事件。pattern 中的 {xxx} 为通配段。
type routeRule struct {
	method       string
	pattern      string
	code         string
	category     string
	severity     string
	resourceType string
}

// rules 覆盖当前全部管理端写操作与敏感读操作。顺序敏感，先匹配者胜。
var rules = []routeRule{
	// 认证与会话
	{"POST", "/api/v1/auth/login", EventLoginSuccess, CategoryAuth, SeverityMedium, "session"},
	{"POST", "/api/v1/auth/refresh", EventRefreshRotated, CategoryAuth, SeverityMedium, "session"},
	{"POST", "/api/v1/auth/logout", EventLogout, CategoryAuth, SeverityInfo, "session"},
	{"POST", "/api/v1/auth/change-password", EventPasswordChanged, CategoryAuth, SeverityHigh, "user"},

	// 用户与 RBAC
	{"POST", "/api/v1/users", EventUserCreated, CategoryData, SeverityHigh, "user"},
	{"POST", "/api/v1/users/{id}/role", EventRoleAssigned, CategoryRBAC, SeverityHigh, "user"},
	{"POST", "/api/v1/users/{id}/status", EventUserStatusChanged, CategoryData, SeverityHigh, "user"},
	{"POST", "/api/v1/users/{id}/reset-password", EventUserPasswordReset, CategoryData, SeverityHigh, "user"},
	{"PUT", "/api/v1/users/{id}", EventUserUpdated, CategoryData, SeverityHigh, "user"},
	{"DELETE", "/api/v1/users/{id}", EventUserDeleted, CategoryData, SeverityHigh, "user"},
	{"GET", "/api/v1/users", EventUserListViewed, CategoryData, SeverityMedium, "user"},
	{"POST", "/api/v1/roles", EventRoleCreated, CategoryRBAC, SeverityHigh, "role"},
	{"PUT", "/api/v1/roles/{id}", EventPermissionChanged, CategoryRBAC, SeverityCritical, "role"},
	{"DELETE", "/api/v1/roles/{id}", EventRoleDeleted, CategoryRBAC, SeverityCritical, "role"},

	// API Key 与租户
	{"POST", "/api/v1/api-keys", EventAPIKeyCreated, CategoryAuth, SeverityHigh, "api_key"},
	{"POST", "/api/v1/api-keys/{id}/status", EventAPIKeyStatus, CategoryAuth, SeverityHigh, "api_key"},
	// 更具体的 /permanent 路径必须排在 /{id} 之前（Infer 按段数+字面量匹配，这里段数不同但保持顺序清晰）。
	{"DELETE", "/api/v1/api-keys/{id}/permanent", EventAPIKeyDeleted, CategoryAuth, SeverityHigh, "api_key"},
	{"DELETE", "/api/v1/api-keys/{id}", EventAPIKeyRevoked, CategoryAuth, SeverityHigh, "api_key"},
	{"GET", "/api/v1/api-keys", EventAPIKeyListViewed, CategoryAuth, SeverityMedium, "api_key"},
	{"POST", "/api/v1/tenants", EventTenantCreated, CategorySystem, SeverityCritical, "tenant"},

	// Provider / 模型 / 路由 / 预算
	{"POST", "/api/v1/providers", EventProviderCreated, CategoryProvider, SeverityHigh, "provider"},
	{"PUT", "/api/v1/providers/{id}", EventProviderUpdated, CategoryProvider, SeverityHigh, "provider"},
	{"DELETE", "/api/v1/providers/{id}", EventProviderDeleted, CategoryProvider, SeverityHigh, "provider"},
	{"POST", "/api/v1/providers/{id}/toggle", EventProviderToggled, CategoryProvider, SeverityHigh, "provider"},
	{"POST", "/api/v1/providers/{id}/test", EventProviderTested, CategoryProvider, SeverityLow, "provider"},
	{"POST", "/api/v1/models", EventModelCreated, CategoryModel, SeverityMedium, "model"},
	{"PUT", "/api/v1/models/{id}", EventModelUpdated, CategoryModel, SeverityHigh, "model"},
	{"DELETE", "/api/v1/models/{id}", EventModelDeleted, CategoryModel, SeverityHigh, "model"},
	{"POST", "/api/v1/models/sync", EventModelSynced, CategoryModel, SeverityMedium, "model"},
	{"POST", "/api/v1/models/batch-delete", EventModelDeleted, CategoryModel, SeverityHigh, "model"},
	{"PUT", "/api/v1/routing/strategies/{id}", EventRouterUpdated, CategoryRouter, SeverityHigh, "strategy"},
	{"PUT", "/api/v1/budget", EventBudgetUpdated, CategoryBudget, SeverityHigh, "budget"},
	{"POST", "/api/v1/cost/prices", EventPriceUpdated, CategoryCost, SeverityHigh, "price"},

	// 审计自身（查看/导出审计也是敏感操作）
	{"GET", "/api/v1/audit/logs", EventAuditLogsViewed, CategoryAudit, SeverityMedium, "audit_log"},
	{"POST", "/api/v1/audit/export", EventAuditExport, CategoryAudit, SeverityHigh, "audit_log"},
}

// Inferred 是从 HTTP 请求推断出的审计元数据。
type Inferred struct {
	EventCode    string
	Category     string
	Severity     string
	ResourceType string
	ResourceID   string
	Action       string
}

// Infer 根据 method + path 匹配事件规则。未匹配时返回通用的 ENDPOINT_ACCESSED。
func Infer(method, urlPath string) Inferred {
	parts := strings.Split(strings.Trim(urlPath, "/"), "/")
	action := actionFor(method)
	for _, rule := range rules {
		if !strings.EqualFold(rule.method, method) {
			continue
		}
		rp := strings.Split(strings.Trim(rule.pattern, "/"), "/")
		if len(rp) != len(parts) {
			continue
		}
		resourceID := ""
		matched := true
		for i := range rp {
			if strings.HasPrefix(rp[i], "{") && strings.HasSuffix(rp[i], "}") {
				if i == len(parts)-1 || (i == 2 && len(parts) > 3) {
					resourceID = parts[i]
				}
				continue
			}
			if rp[i] != parts[i] {
				matched = false
				break
			}
		}
		if matched {
			return Inferred{
				EventCode: rule.code, Category: rule.category, Severity: rule.severity,
				ResourceType: rule.resourceType, ResourceID: resourceID, Action: action,
			}
		}
	}
	return Inferred{
		EventCode: EventEndpointAccessed, Category: CategorySystem,
		Severity: SeverityInfo, ResourceType: "endpoint", Action: action,
	}
}

func actionFor(method string) string {
	switch strings.ToUpper(method) {
	case "POST":
		return "CREATE"
	case "PUT", "PATCH":
		return "UPDATE"
	case "DELETE":
		return "DELETE"
	default:
		return "READ"
	}
}

// ResultFromStatus 把 HTTP 状态码映射为审计结果。
func ResultFromStatus(code int) string {
	switch {
	case code >= 200 && code < 300:
		return ResultSuccess
	case code == 401 || code == 403:
		return ResultDenied
	default:
		return ResultFailed
	}
}

// EventCodeForResult 修正随结果变化的事件码（如登录失败、拒绝访问）。
func EventCodeForResult(inferred Inferred, result string, isAPIKey bool) (string, string) {
	// 登录失败是认证事件而非 RBAC 拒绝，即使 HTTP 401 映射到 DENIED 也要保留语义。
	if inferred.EventCode == EventLoginSuccess && result != ResultSuccess {
		return EventLoginFailure, SeverityMedium
	}
	if result == ResultDenied {
		if isAPIKey {
			return EventAPIKeyAuthFailure, SeverityMedium
		}
		return EventAccessDenied, SeverityMedium
	}
	return inferred.EventCode, inferred.Severity
}
