package types

// 规范权限目录。每个管理端点声明恰好一个所需权限；字符串须与 0013 seed 及前端路由 meta 一致。
const (
	PermDashboardRead = "dashboard:read"

	PermProviderRead   = "provider:read"
	PermProviderWrite  = "provider:write"
	PermProviderDelete = "provider:delete"

	PermModelRead   = "model:read"
	PermModelWrite  = "model:write"
	PermModelDelete = "model:delete"

	PermRouterRead  = "router:read"
	PermRouterWrite = "router:write"

	PermPromptRead  = "prompt:read"
	PermPromptWrite = "prompt:write"

	PermQualityRead  = "quality:read"
	PermQualityWrite = "quality:write"

	// PermSandboxRead 沙箱作业查询权限（作业载荷可能含提交源码与执行输出）。
	PermSandboxRead = "sandbox:read"

	PermUsageRead = "usage:read"
	PermCostRead  = "cost:read"

	PermBudgetRead  = "budget:read"
	PermBudgetWrite = "budget:write"

	PermUserRead  = "system:user:read"
	PermUserWrite = "system:user:write"

	PermRoleRead  = "system:role:read"
	PermRoleWrite = "system:role:write"

	PermAPIKeyRead  = "system:apikey:read"
	PermAPIKeyWrite = "system:apikey:write"

	PermTenantRead  = "system:tenant:read"
	PermTenantWrite = "system:tenant:write"

	// PermAuditRead 审计日志只读权限（高危险等级，仅授予受信任角色）。
	PermAuditRead = "audit:read"

	// 调优 #7：告警规则与事件。
	PermAlertRead  = "alert:read"
	PermAlertWrite = "alert:write"

	// PermTenantSwitch 允许跨租户操作（平台管理员通配符持有）。
	PermTenantSwitch = "tenant:switch"

	// PermChatExecute 数据面推理执行权限：/v1/chat/completions 等模型调用要求此权限。
	// API Key 不再自带权限——授权时实时解析其 owner 用户的角色权限。
	PermChatExecute = "chat:execute"

	// PermWildcard 通配全部权限（内置 admin 角色）。
	PermWildcard = "*"
)

// CapChat 为历史遗留：API Key 治理改造后授权以 owner 角色的 PermChatExecute 为准，
// permissions JSONB 列不再作为授权依据（保留仅供旧数据展示）。
const (
	CapChat = "chat"
)

// AllPermissions 是供 /permissions 目录端点与角色编辑 UI 使用的完整列表。
var AllPermissions = []string{
	PermDashboardRead,
	PermChatExecute,
	PermProviderRead, PermProviderWrite, PermProviderDelete,
	PermModelRead, PermModelWrite, PermModelDelete,
	PermRouterRead, PermRouterWrite,
	PermPromptRead, PermPromptWrite,
	PermQualityRead, PermQualityWrite, PermSandboxRead,
	PermUsageRead, PermCostRead,
	PermBudgetRead, PermBudgetWrite,
	PermUserRead, PermUserWrite,
	PermRoleRead, PermRoleWrite,
	PermAPIKeyRead, PermAPIKeyWrite,
	PermTenantRead, PermTenantWrite,
	PermTenantSwitch,
	PermAuditRead,
	PermAlertRead, PermAlertWrite,
}

// HasPerm 通配感知地判断权限集是否满足所需权限。
func HasPerm(perms []string, want string) bool {
	for _, p := range perms {
		if p == PermWildcard || p == want {
			return true
		}
	}
	return false
}

// HasCap 判断能力集是否含某粗粒度能力（数据面）。
func HasCap(caps []string, want string) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

// IsPlatformAdmin 判断权限集是否含通配符。
func IsPlatformAdmin(perms []string) bool {
	for _, p := range perms {
		if p == PermWildcard {
			return true
		}
	}
	return false
}
