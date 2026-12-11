// Package iface 定义 Prompt 模块对外/对内的端口（Ports）。
// 端口由 Prompt 模块定义，由其他模块实现（Application / Provider / Cost 等）。
package iface

import "context"

// OptimizationModelExecutor 是智能优化调用模型的端口。
// 由 Application 层实现（内部走 ProviderManager → 优化模型）。
//
// 约束：
//   - 调用方不得传入业务 Tool Definition，优化模型只负责改写文本，不能执行工具调用。
//   - 实现方必须设置 Temperature ≤ 0.2、DisableTools=true。
//   - 实现方必须把本次调用的 token 和费用写入 usage_ledger（关联同一个 request_id，但独立 call_record）。
//   - 失败 / 超时由调用方决定降级策略（通常回退到规则优化版本）。
type OptimizationModelExecutor interface {
	// ExecuteOptimization 调用优化模型执行一次 Prompt 改写任务。
	ExecuteOptimization(ctx context.Context, params OptimizationParams) (*OptimizationResult, error)
}

// OptimizationParams 是一次智能优化调用的输入。
type OptimizationParams struct {
	// RequestID 业务请求 ID（用于收益记账与追溯，实现方需关联同一个 request_id）。
	RequestID string
	// TenantID 租户 ID（用于 usage_ledger 归属，可空表示默认租户）。
	TenantID string
	// SystemPrompt 优化器自身的 System Prompt（版本化模板，固定内容）。
	SystemPrompt string
	// UserPrompt 传入优化模型的待改写文本：通常是规则优化后的 Prompt（保护片段仍用占位符标记）。
	UserPrompt string
	// ProtectedPlaceholders 明确告知模型这些占位符绝对不可修改（键为占位符，值为原始片段说明）。
	ProtectedPlaceholders map[string]string
	// Mode 优化模式：conservative / balanced / aggressive。
	Mode string
	// ModelHint 建议使用的优化模型名（可空，实现方可忽略）。
	ModelHint string
	// PreferLocal 要求实现方优先选择本地 Provider（如 ollama），避免把辅助
	// 改写任务送到云模型产生费用。本地无可用模型时实现方可回退到任意健康模型，
	// 除非实现方另有更严格约束。默认 false 保持既有调用行为。
	PreferLocal bool
	// MaxTokens 优化结果的最大输出 Token（0 表示使用默认值）。
	MaxTokens int
	// Temperature 优化 Temperature（越低越稳，0 表示实现方使用默认值 0.1）。
	Temperature float64
}

// OptimizationResult 是一次智能优化调用的结果。
type OptimizationResult struct {
	// Content 优化模型返回的原始文本或 JSON 字符串（由调用方解析）。
	Content string
	// StructuredJSON 如果实现方走 JSON 输出协议，可直接提供解析后的 JSON 字符串，避免重复解析。
	StructuredJSON string
	// InputTokens 本次模型调用的输入 Token（必须是 Provider 返回的精确值）。
	InputTokens int
	// OutputTokens 本次模型调用的输出 Token。
	OutputTokens int
	// TotalTokens 合计 Token。
	TotalTokens int
	// Cost 本次调用费用（单位 USD；实现方可返回 0 表示未计量）。
	Cost float64
	// ProviderCallID 关联 call_records.id（由 Application 层在记账链路填入；智能优化层只透传）。
	ProviderCallID string
	// ProviderID 优化模型的 Provider 标识（用于日志/追溯）。
	ProviderID string
	// ModelID 优化模型的 model_registry UUID（可空）。
	ModelID string
	// ExternalModelID 上游 Provider 的模型名（如 ollama/qwen2.5:7b）。
	ExternalModelID string
	// LatencyMs 本次调用耗时毫秒。
	LatencyMs int64
}

// OptimizationModelExecutorFunc 是 OptimizationModelExecutor 的函数适配器。
// 便于测试时用内联 stub 替换。
type OptimizationModelExecutorFunc func(ctx context.Context, params OptimizationParams) (*OptimizationResult, error)

// ExecuteOptimization 实现 OptimizationModelExecutor 接口。
func (f OptimizationModelExecutorFunc) ExecuteOptimization(ctx context.Context, params OptimizationParams) (*OptimizationResult, error) {
	return f(ctx, params)
}
