package types

import (
	"encoding/json"
	"time"
)

// ContextCommitInput 是上下文压缩结果落库的输入。
//
// Budget / Policy 直接使用 JSON 原文，避免 types 包反向依赖 context 包。
type ContextCommitInput struct {
	RequestID string
	TenantID  string
	ModelID   string
	Status    string

	OriginalTokens   int64
	CompressedTokens int64
	SavedTokens      int64
	SavingRatio      float64

	Budget json.RawMessage
	Policy json.RawMessage

	Summarized          bool
	SummaryTokens       int64
	SummaryModel        string
	SummaryInputTokens  int64
	SummaryOutputTokens int64
	SummaryCost         float64
	SummaryDurationMs   int64
	SummarizedMessages  int

	Warnings       []string
	RollbackReason string
	DurationMs     int64

	// OriginalSnapshot 是压缩前的历史快照（必填）。
	OriginalSnapshot string
	// CompressedSnapshot 是压缩后的历史快照（仅成功压缩时写入）。
	CompressedSnapshot string
	// SummarySnapshot 是摘要正文（未生成摘要时为空，不落快照）。
	SummarySnapshot string
}

// ContextCommitRecord 是持久化后的上下文压缩运行记录。
type ContextCommitRecord struct {
	ID              string `json:"id"`
	RequestRecordID string `json:"request_record_id"`
	RequestID       string `json:"request_id"`
	ModelID         string `json:"model_id,omitempty"`
	Status          string `json:"status"`

	OriginalTokens   int64   `json:"original_tokens"`
	CompressedTokens int64   `json:"compressed_tokens"`
	SavedTokens      int64   `json:"saved_tokens"`
	SavingRatio      float64 `json:"saving_ratio"`

	Budget map[string]any `json:"budget,omitempty"`
	Policy map[string]any `json:"policy,omitempty"`

	Summarized          bool    `json:"summarized"`
	SummaryTokens       int64   `json:"summary_tokens"`
	SummaryModel        string  `json:"summary_model,omitempty"`
	SummaryInputTokens  int64   `json:"summary_input_tokens"`
	SummaryOutputTokens int64   `json:"summary_output_tokens"`
	SummaryCost         float64 `json:"summary_cost"`
	SummaryDurationMs   int64   `json:"summary_duration_ms"`
	SummarizedMessages  int     `json:"summarized_messages"`

	Warnings       []string  `json:"warnings,omitempty"`
	RollbackReason string    `json:"rollback_reason,omitempty"`
	DurationMs     int64     `json:"duration_ms"`
	TenantID       string    `json:"tenant_id,omitempty"` // 归属租户（用于管理端越权校验）
	CreatedAt      time.Time `json:"created_at"`
}

// ContextCompressionSnapshot 是压缩过程的一个版本快照。
type ContextCompressionSnapshot struct {
	VersionType string    `json:"version_type"`
	ContentHash string    `json:"content_hash"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"created_at"`
}

// ContextCommitDetail 是运行记录 + 多版本快照的追溯结果。
type ContextCommitDetail struct {
	Run       *ContextCommitRecord         `json:"run"`
	Snapshots []ContextCompressionSnapshot `json:"snapshots"`
}
