package algorithm

import (
	"context"
	"fmt"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// ConstraintInput 是硬约束检查的输入（TASK-P07-008）。
type ConstraintInput struct {
	// InputTokens + ExpectedOutput 需 <= 模型 ContextWindow
	InputTokens    int
	ExpectedOutput int
	// OpenProviders：熔断器处于 OPEN 状态的 provider_id 集合，命中即排除。
	OpenProviders map[string]bool
	// BudgetCheck 可为 nil（关闭预算约束）。返回错误则排除该候选。
	// 由调用方注入具体 Cost/Budget 实现，本包保持无 DB 依赖。
	BudgetCheck func(ctx context.Context, modelID string, estimatedCost float64) error
	TenantID    string
	// Sensitive 为本次请求的敏感度标记；AllowCloud 为租户级云端模型开关（默认 true）。
	// 二者同时命中（敏感请求 + 租户禁止云端）时，IsCloud 候选被硬过滤，
	// 排除原因固定以 "filtered_by=privacy" 开头，供决策日志审计。
	Sensitive  bool
	AllowCloud bool
}

// CheckHardConstraints 返回候选违反的硬约束原因列表；空表示通过。
func CheckHardConstraints(ctx context.Context, c *rtypes.ModelCandidate, estimatedCost float64, in ConstraintInput) []string {
	var reasons []string

	// 上下文窗口约束
	needed := in.InputTokens + in.ExpectedOutput
	if c.ContextWindow > 0 && needed > c.ContextWindow {
		reasons = append(reasons, fmt.Sprintf("context_window_exceeded:need=%d have=%d", needed, c.ContextWindow))
	}

	// Provider 健康约束：DB 健康状态明确 unhealthy 则排除
	if c.HealthStatus == "unhealthy" {
		reasons = append(reasons, "provider_unhealthy:"+c.ProviderID)
	}

	// 熔断约束：Provider 处于 OPEN 则排除
	if in.OpenProviders != nil && in.OpenProviders[c.ProviderID] {
		reasons = append(reasons, "circuit_open:"+c.ProviderID)
	}

	// P1-4 隐私硬约束：敏感请求 + 租户禁止云端 → 排除云端 Provider 模型。
	// 用 FilteredByPrivacy 原因码前缀，决策日志据此审计过滤行为。
	if in.Sensitive && !in.AllowCloud && c.IsCloud {
		reasons = append(reasons, "filtered_by=privacy:cloud_provider:"+c.ProviderID)
	}

	// 预算约束：调用方注入，返回错误则排除
	if in.BudgetCheck != nil {
		if err := in.BudgetCheck(ctx, c.ModelID, estimatedCost); err != nil {
			reasons = append(reasons, fmt.Sprintf("budget_exceeded:%v", err))
		}
	}

	return reasons
}
