// Package context 定义上下文压缩引擎的数据结构。
//
// Phase 1：基础框架 + Token 预算管理器 + 触发逻辑。
//
// 设计参考 docs/05-prompt/05-上下文压缩引擎设计.md。
package context

// CompressionStatus 是上下文压缩的结果状态。
type CompressionStatus string

const (
	StatusSkipped    CompressionStatus = "skipped"
	StatusSucceeded  CompressionStatus = "succeeded"
	StatusNoBenefit  CompressionStatus = "no_benefit"
	StatusFailed     CompressionStatus = "failed"
	StatusRejected   CompressionStatus = "rejected"
	StatusRolledBack CompressionStatus = "rolled_back"
)

// RetentionLevel 是消息保留等级。
type RetentionLevel string

const (
	LevelP0 RetentionLevel = "P0" // 强制保留，不允许摘要替代
	LevelP1 RetentionLevel = "P1" // 高优先级，必须保留关键内容
	LevelP2 RetentionLevel = "P2" // 普通重要，可以摘要
	LevelP3 RetentionLevel = "P3" // 低价值，可压缩或从视图省略
)

// MessageEntry 是历史消息的轻量表示（给 Budget 管理器和后续压缩步骤用）。
//
// 注意：Context 模块只持有 MessageEntry 的只读副本；原始历史消息由上层（Application）管理。
type MessageEntry struct {
	Sequence int64  `json:"sequence"`
	Role     string `json:"role"`
	Content  string `json:"content"`
	ToolCall string `json:"tool_call,omitempty"`
	ToolName string `json:"tool_name,omitempty"`
	Tokens   int64  `json:"tokens"`
	// Importance 是重要性评分（0~1），Phase 1 先用规则打分。
	Importance float64 `json:"importance"`
	// Level 是保留等级。
	Level RetentionLevel `json:"level"`
	// Recent 标记是否属于最近保留窗口。
	Recent bool `json:"recent"`
}

// TriggerPolicy 是上下文压缩的触发阈值。
type TriggerPolicy struct {
	// MaxContextUsageRatio 上下文使用率超过该值时开始评估压缩（默认 0.75）。
	MaxContextUsageRatio float64 `json:"max_context_usage_ratio"`
	// MinHistoryTokens 历史 Token 不足时不执行智能摘要（默认 2000）。
	MinHistoryTokens int64 `json:"min_history_tokens"`
	// MinExpectedSavingTokens 预估节省低于该值时跳过（默认 500）。
	MinExpectedSavingTokens int64 `json:"min_expected_saving_tokens"`
	// SafetyMarginRatio 安全余量占模型窗口比例（默认 0.05）。
	SafetyMarginRatio float64 `json:"safety_margin_ratio"`
	// MinSafetyMarginTokens 最低安全余量 Token（默认 256）。
	MinSafetyMarginTokens int64 `json:"min_safety_margin_tokens"`
	// MaxSummaryBudgetRatio 摘要 Token 预算上限占历史预算比例（默认 0.40）。
	MaxSummaryBudgetRatio float64 `json:"max_summary_budget_ratio"`
	// RecentMinTurns 最近保留的最少对话轮次（默认 2）。
	RecentMinTurns int `json:"recent_min_turns"`
	// RecentMaxTurns 最近保留的最多对话轮次（默认 4）。
	RecentMaxTurns int `json:"recent_max_turns"`
}

// DefaultTriggerPolicy 返回内置默认触发策略。
func DefaultTriggerPolicy() TriggerPolicy {
	return TriggerPolicy{
		MaxContextUsageRatio:    0.75,
		MinHistoryTokens:        2000,
		MinExpectedSavingTokens: 500,
		SafetyMarginRatio:       0.05,
		MinSafetyMarginTokens:   256,
		MaxSummaryBudgetRatio:   0.40,
		RecentMinTurns:          2,
		RecentMaxTurns:          4,
	}
}

// ContextBudget 是单次压缩可用的 Token 预算分解。
//
// 来自设计文档 5.2 节：
//
//	T_available = T_window - T_system - T_developer - T_current - T_tools - T_reserved_output - T_safety
type ContextBudget struct {
	ModelID                string `json:"model_id"`
	ContextWindow          int64  `json:"context_window"`
	SystemTokens           int64  `json:"system_tokens"`
	DeveloperTokens        int64  `json:"developer_tokens"`
	CurrentRequestTokens   int64  `json:"current_request_tokens"`
	ToolDefinitionTokens   int64  `json:"tool_definition_tokens"`
	ReservedOutputTokens   int64  `json:"reserved_output_tokens"`
	SafetyMarginTokens     int64  `json:"safety_margin_tokens"`
	AvailableHistoryTokens int64  `json:"available_history_tokens"`
	OriginalHistoryTokens  int64  `json:"original_history_tokens"`
	Estimated              bool   `json:"estimated"`
}

// NeedsCompression 判断是否达到触发阈值。
//
// 触发条件：
//  1. OriginalHistoryTokens > 0（有历史可压缩）
//  2. 使用率 >= MaxContextUsageRatio（上下文接近窗口）
func (b ContextBudget) NeedsCompression(p TriggerPolicy) bool {
	if b.ContextWindow <= 0 || b.OriginalHistoryTokens <= 0 {
		return false
	}
	usage := float64(b.OriginalHistoryTokens) / float64(b.ContextWindow)
	return usage >= p.MaxContextUsageRatio
}

// HistoryShortfall 返回历史 Token 超出预算的部分（= 需要压缩的 Token）。
// 若 <= 0 表示历史在预算内。
func (b ContextBudget) HistoryShortfall() int64 {
	diff := b.OriginalHistoryTokens - b.AvailableHistoryTokens
	if diff < 0 {
		return 0
	}
	return diff
}

// CompressionResult 是一次上下文压缩的结果。
type CompressionResult struct {
	// CompressionID 是落库后的压缩记录 ID（未落库时为空）。
	CompressionID    string            `json:"compression_id,omitempty"`
	RequestID        string            `json:"request_id,omitempty"`
	Status           CompressionStatus `json:"status"`
	Budget           ContextBudget     `json:"budget"`
	Policy           TriggerPolicy     `json:"policy"`
	OriginalMsgs     []MessageEntry    `json:"original_messages"`
	CompressedMsgs   []MessageEntry    `json:"compressed_messages,omitempty"`
	OriginalTokens   int64             `json:"original_tokens"`
	CompressedTokens int64             `json:"compressed_tokens"`
	SavedTokens      int64             `json:"saved_tokens"`
	SavingRatio      float64           `json:"saving_ratio"`
	Warnings         []string          `json:"warnings,omitempty"`
	RollbackReason   string            `json:"rollback_reason,omitempty"`
	DurationMs       int64             `json:"duration_ms"`

	// Summarize 阶段结果（Phase 2）。
	Summarized          bool    `json:"summarized"`
	Summary             string  `json:"summary,omitempty"`
	SummaryTokens       int64   `json:"summary_tokens,omitempty"`
	SummaryTruncated    bool    `json:"summary_truncated,omitempty"`
	SummaryModel        string  `json:"summary_model,omitempty"`
	SummaryInputTokens  int64   `json:"summary_input_tokens,omitempty"`
	SummaryOutputTokens int64   `json:"summary_output_tokens,omitempty"`
	SummaryCost         float64 `json:"summary_cost,omitempty"`
	SummaryDurationMs   int64   `json:"summary_duration_ms,omitempty"`
	SummarizedMessages  int     `json:"summarized_messages,omitempty"`
}
