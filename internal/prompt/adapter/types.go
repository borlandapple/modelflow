// Package adapter 实现模型适配引擎。
//
// Phase 1 只做 Prompt IR 基础结构 + 安全适配转换器（safe 策略）。
// 不做 Tool Emulation / 智能摘要 / 跨模块调用。
//
// 设计参考 docs/05-prompt/06-模型适配引擎设计.md。
package adapter

// Strategy 是适配策略。
type Strategy string

const (
	StrategyNone       Strategy = "none"
	StrategySafe       Strategy = "safe"
	StrategyCompatible Strategy = "compatible"
	StrategyStrict     Strategy = "strict"
)

// Status 是适配结果状态。
type Status string

const (
	StatusUnchanged Status = "unchanged"
	StatusAdapted   Status = "adapted"
	StatusDegraded  Status = "degraded"
	StatusRejected  Status = "rejected"
)

// OperationType 是一次转换操作的类型。
type OperationType string

const (
	OpNormalizeContent      OperationType = "normalize_content"
	OpMapParameter          OperationType = "map_parameter"
	OpMapResponseFormat     OperationType = "map_response_format"
	OpMapRole               OperationType = "map_role"
	OpNormalizeToolCalls    OperationType = "normalize_tool_calls"
	OpDropOptionalParameter OperationType = "drop_optional_parameter"
	OpRejectUnsupported     OperationType = "reject_unsupported_feature"
)

// AdaptationOptions 是单次适配请求的可选项。
type AdaptationOptions struct {
	Strategy Strategy `json:"strategy"`
	// StrictMode 默认 true：任何可能影响语义的转换都拒绝。
	StrictMode bool `json:"strict_mode"`
	// AllowRoleMapping 默认 false：不允许 Role 映射。
	AllowRoleMapping bool `json:"allow_role_mapping"`
	// AllowToolEmulation 默认 false：不允许文本协议模拟 Tool Calling。
	AllowToolEmulation bool `json:"allow_tool_emulation"`
	// PreserveUnknownFields 默认 true：未知字段保留不丢弃。
	PreserveUnknownFields bool `json:"preserve_unknown_fields"`
}

// DefaultAdaptationOptions 返回内置默认选项（与设计文档 6.2 节一致）。
func DefaultAdaptationOptions() AdaptationOptions {
	return AdaptationOptions{
		Strategy:              StrategySafe,
		StrictMode:            true,
		AllowRoleMapping:      false,
		AllowToolEmulation:    false,
		PreserveUnknownFields: true,
	}
}

// Operation 是一次具体转换操作。
type Operation struct {
	Type         OperationType `json:"type"`
	TargetPath   string        `json:"target_path"`
	Reason       string        `json:"reason"`
	SemanticRisk bool          `json:"semantic_risk"`
	Authorized   bool          `json:"authorized"`
}

// Result 是一次模型适配的结果。
type Result struct {
	Status       Status      `json:"status"`
	Operations   []Operation `json:"operations,omitempty"`
	Warnings     []string    `json:"warnings,omitempty"`
	RejectReason string      `json:"reject_reason,omitempty"`
	// InputTokensBefore/After 只做估算，标记 Estimated。
	InputTokensBefore int64  `json:"input_tokens_before"`
	InputTokensAfter  int64  `json:"input_tokens_after"`
	TokenAccuracy     string `json:"token_accuracy"`
	DurationMs        int64  `json:"duration_ms"`
	// Rendered 是按目标模型风格渲染后的请求（Phase 06）。
	Rendered *RenderedPrompt `json:"rendered,omitempty"`
}
