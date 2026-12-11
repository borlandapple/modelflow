// Package iface 定义 Quality 模块对外暴露的接口（TASK-P08-008）。
// 由调用方（Application）依赖，Quality 模块实现。
package iface

import (
	"context"

	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

// QualityRequest 是一次输出质量评估的输入。
// RequiredKeywords / RequiredSections 来自请求 metadata.modelflow_quality（可选）；
// JSONSchema 来自 OpenAI response_format.json_schema（可选）。
type QualityRequest struct {
	RequestID       string // 业务 request_id（TEXT）
	RequestRecordID string // request_records.id（落库 FK）
	CallRecordID    string // call_records.id（落库 FK）
	TenantID        string
	ModelID         string // model_registry.id
	OriginalPrompt  string
	ModelOutput     string

	OutputFormat     string // json | markdown | code | text | ""
	JSONSchema       map[string]any
	RequiredKeywords []string
	RequiredSections []string
	CodeLanguage     string // go | python | typescript | ...（显式 hint，空则从围栏推断）

	// P1-2：显式 code_language 时把代码交给沙箱异步执行。
	// 主链路只记录"已排队"，不得把 queued 当作验证通过。
	DisableSandbox bool

	// P1-3：任务类型/复杂度决定六维评分初始权重；DimensionWeights 可由管理员/单次请求覆盖。
	TaskType         string             // general | code_generation | json_output | qa | summarization
	Complexity       string             // simple | medium | complex（空表示未分类）
	DimensionWeights map[string]float64 // 可选，键为 qtypes.Dimension，无效时回退任务类型默认权重

	// DisableJudge 允许单次请求关闭 Judge（metadata.modelflow_quality.judge=false），
	// 用于低风险/高吞吐场景的成本控制。全局 JudgeEnabled 为 false 时本字段无意义。
	DisableJudge bool
}

// QualityResult 是评估输出。
type QualityResult struct {
	Score           float64 // 0-100（规则分 + Judge 检查后的最终分）
	Passed          bool
	FailureCategory qtypes.FailureCategory
	UpgradeDecision qtypes.UpgradeDecision
	Details         []string
	Checks          []qtypes.CheckDetail
	DurationMs      int64

	// RuleScore / JudgeScore 用于对比规则级与 LLM 级语义评估（P1-1）。
	// Judge 未启用、失败或判定 inconclusive 时 JudgeScore 仍可能为数值，但对应检查会被跳过。
	RuleScore   *float64 `json:"rule_score,omitempty"`
	JudgeScore  *float64 `json:"judge_score,omitempty"`
	JudgeResult string   `json:"judge_result,omitempty"` // pass | fail | inconclusive

	// P1-3：六维评分与 7 态建议。Dimensions 中 skipped 维度不参与加权归一化。
	// ProfileVersion/ProfileSamples 非空时表示本次评分使用了画像权重（样本>=5）。
	Dimensions      []qtypes.DimensionScore `json:"dimensions,omitempty"`
	SuggestedAction qtypes.SuggestedAction  `json:"suggested_action,omitempty"`
	TaskType        string                  `json:"task_type,omitempty"`
	Complexity      string                  `json:"complexity,omitempty"`
	ProfileVersion  string                  `json:"profile_version,omitempty"`
	ProfileSamples  int64                   `json:"profile_samples,omitempty"`
	JudgeReason     string                  `json:"judge_reason,omitempty"`
	JudgeEvidence   string                  `json:"judge_evidence,omitempty"`
	JudgeModel      string                  `json:"judge_model,omitempty"`
	JudgeTokens     int                     `json:"judge_tokens,omitempty"`
	JudgeCost       float64                 `json:"judge_cost,omitempty"`
	JudgeLatencyMs  int64                   `json:"judge_latency_ms,omitempty"`

	// P1-2：沙箱执行是异步的，响应只携带作业 ID 与 queued 状态。
	SandboxJobID  string `json:"sandbox_job_id,omitempty"`
	SandboxStatus string `json:"sandbox_status,omitempty"`
}

// QualityEvaluator 是质量评估接口。Evaluate 永不返回业务错误中断请求——
// 内部异常降级为 UNKNOWN 分类；error 仅在参数非法时返回。
type QualityEvaluator interface {
	Evaluate(ctx context.Context, req QualityRequest) (*QualityResult, error)
}

// JudgeInput 是 Quality 交给 App 层的 Judge 调用输入。
// App 层负责通过统一的 Provider 链路执行（并沉淀 Token/费用到账本）。
type JudgeInput struct {
	RequestID    string
	TenantID     string
	ModelHint    string
	SystemPrompt string
	UserPrompt   string
}

// JudgeOutput 是 Judge 调用结果，Usage/Cost 仅用于可观测性，
// 真正的计费已由 App 层在调用时写入 usage_ledger。
type JudgeOutput struct {
	Content      string
	InputTokens  int
	OutputTokens int
	TotalTokens  int
	Cost         float64
	LatencyMs    int64
	Model        string
}

// Judge 是由 App 层实现、Quality 层消费的窄端口。
// 实现方不得中断用户请求：任何失败都应返回 error 由 QualityService 降级。
type Judge interface {
	Evaluate(ctx context.Context, in JudgeInput) (*JudgeOutput, error)
}

// SandboxRequest 是 Quality 交给 App 层的不可信代码作业。
// 只有 CodeLanguage 显式声明时才会创建；Source 不得写入日志。
type SandboxRequest struct {
	TenantID     string
	RequestID    string
	CallRecordID string
	ModelID      string
	Language     string
	Source       string
}

// SandboxSubmission 仅表示作业已排队，不代表代码执行通过。
type SandboxSubmission struct {
	JobID  string
	Status string
}

// SandboxSubmitter 把代码作业交给独立 Sandbox Worker（P1-2）。
// 任何失败都应返回 error，由 QualityService 降级为"未验证"。
type SandboxSubmitter interface {
	Submit(ctx context.Context, in SandboxRequest) (*SandboxSubmission, error)
}

// ProfileRefreshEmitter 把画像刷新请求写入持久化队列（P1-3）。
// 画像更新在 Worker 异步完成，质量评估主链路只发事件、不等待统计结果。
type ProfileRefreshEmitter interface {
	EmitProfileRefresh(ctx context.Context, tenantID, modelID, taskType, complexity, idempotencyKey string) error
}
