package types

import "time"

// 优化运行状态（与 prompt_optimization_runs.status 枚举一致）。
const (
	StatusRunning    = "running"
	StatusSucceeded  = "succeeded"
	StatusFailed     = "failed"
	StatusSkipped    = "skipped"
	StatusRolledBack = "rolled_back"
)

// Change 记录一条规则对某条消息的改动。
type Change struct {
	RuleID       string `json:"rule_id"`
	MessageIndex int    `json:"message_index"`
	Description  string `json:"description"`
	BeforeChars  int    `json:"before_chars"`
	AfterChars   int    `json:"after_chars"`
}

// OptimizationStats 是优化的量化结果。
type OptimizationStats struct {
	OriginalTokens  int64   `json:"original_tokens"`
	OptimizedTokens int64   `json:"optimized_tokens"`
	TokensSaved     int64   `json:"tokens_saved"`
	SavingsRatio    float64 `json:"savings_ratio"`
	// P1-7 净收益三元组（口径见 docs/05-prompt/09）。
	GrossSaving        float64 `json:"gross_saving"`
	OptimizationCost   float64 `json:"optimization_cost"`
	NetSaving          float64 `json:"net_saving"`
	Currency           string  `json:"currency,omitempty"`
	PriceSource        string  `json:"price_source,omitempty"` // priced | unpriced
	OriginalChars      int     `json:"original_chars"`
	OptimizedChars     int     `json:"optimized_chars"`
	ProtectedFragments int     `json:"protected_fragments"`
	CompressedMessages int     `json:"compressed_messages"`
	ToolCount          int     `json:"tool_count"`
}

// IntelligentOptimizationStats 是智能优化阶段的计量结果。
type IntelligentOptimizationStats struct {
	Triggered         bool    `json:"triggered"`
	Skipped           bool    `json:"skipped,omitempty"`
	SkippedReason     string  `json:"skipped_reason,omitempty"`
	Status            string  `json:"status,omitempty"` // succeeded / failed / rolled_back / skipped
	OptimizationModel string  `json:"optimization_model,omitempty"`
	InputTokens       int64   `json:"input_tokens,omitempty"`  // 智能优化调用输入 Token
	OutputTokens      int64   `json:"output_tokens,omitempty"` // 智能优化调用输出 Token
	Cost              float64 `json:"cost,omitempty"`          // 智能优化调用费用
	DurationMs        int64   `json:"duration_ms,omitempty"`   // 智能优化耗时
}

// ValidationCheck 是单条验证项的结果。
type ValidationCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// ValidationResult 是优化后验证器的输出。
type ValidationResult struct {
	Passed          bool              `json:"passed"`
	Checks          []ValidationCheck `json:"checks"`
	Errors          []string          `json:"errors,omitempty"`
	Warnings        []string          `json:"warnings,omitempty"`
	OriginalTokens  int64             `json:"original_tokens"`
	OptimizedTokens int64             `json:"optimized_tokens"`
	TokenSaved      int64             `json:"token_saved"`
	SizeRatio       float64           `json:"size_ratio"`
	CheckedAt       time.Time         `json:"checked_at"`
}

// OptimizedPrompt 是一次规则优化的完整结果。
type OptimizedPrompt struct {
	OptimizationID    string                       `json:"optimization_id,omitempty"`
	RequestID         string                       `json:"request_id,omitempty"`
	Status            string                       `json:"status"`
	RuleVersion       string                       `json:"rule_version"`
	OriginalMessages  []Message                    `json:"original_messages"`
	OptimizedMessages []Message                    `json:"optimized_messages"`
	Fragments         []ProtectedFragment          `json:"fragments,omitempty"`
	Changes           []Change                     `json:"changes,omitempty"`
	AppliedRules      []string                     `json:"applied_rules,omitempty"`
	Stats             OptimizationStats            `json:"stats"`
	IntelligentStats  IntelligentOptimizationStats `json:"intelligent_stats,omitempty"`
	Validation        ValidationResult             `json:"validation"`
	RollbackReason    string                       `json:"rollback_reason,omitempty"`
	Warnings          []string                     `json:"warnings,omitempty"`
	DurationMs        int64                        `json:"duration_ms"`
}

// DuplicateGroup 是一组重复内容（用于分析报告，不直接删除）。
type DuplicateGroup struct {
	Kind           string `json:"kind"` // message | sentence | system_priority
	NormalizedText string `json:"normalized_text"`
	Occurrences    int    `json:"occurrences"`
	MessageIndexes []int  `json:"message_indexes"`
	Suggestion     string `json:"suggestion"`
}

// RecordInput 是优化快照的持久化输入。
type RecordInput struct {
	RequestID         string
	TenantID          string
	ModelID           string
	RuleVersion       string
	Status            string
	ValidationStatus  string
	RollbackReason    string
	OriginalTokens    int64
	OptimizedTokens   int64
	OptimizationCost  float64 // P1-7：智能优化调用费，写入 prompt_optimization_runs.optimization_cost
	DurationMs        int64
	Metadata          map[string]any
	OriginalSnapshot  string
	OptimizedSnapshot string
}

// Record 是持久化后的优化运行记录。
type Record struct {
	ID               string         `json:"id"`
	RequestID        string         `json:"request_id"`
	RequestRecordID  string         `json:"request_record_id"`
	Status           string         `json:"status"`
	OriginalTokens   int64          `json:"original_tokens"`
	OptimizedTokens  int64          `json:"optimized_tokens"`
	TokensSaved      int64          `json:"tokens_saved"`
	OptimizationCost float64        `json:"optimization_cost"` // P1-7
	GrossSaving      float64        `json:"gross_saving"`      // P1-7
	NetSaving        float64        `json:"net_saving"`        // P1-7
	Currency         string         `json:"currency,omitempty"`
	RuleVersion      string         `json:"rule_version"`
	ValidationStatus string         `json:"validation_status"`
	RollbackReason   string         `json:"rollback_reason,omitempty"`
	DurationMs       int64          `json:"duration_ms"`
	TenantID         string         `json:"tenant_id,omitempty"` // 归属租户（用于管理端越权校验）
	Metadata         map[string]any `json:"metadata,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
}

// Snapshot 是原始/优化 Prompt 的存储快照。
type Snapshot struct {
	VersionType string    `json:"version_type"`
	ContentHash string    `json:"content_hash"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"created_at"`
}

// RecordDetail 是运行记录 + 双快照的追溯结果。
type RecordDetail struct {
	Run       *Record    `json:"run"`
	Snapshots []Snapshot `json:"snapshots"`
}
