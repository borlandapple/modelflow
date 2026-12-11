package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/prompt/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// ContextRecordRepo 负责 context_compression_runs 与快照表的写入/查询。
type ContextRecordRepo struct {
	db *database.DB
}

// NewContextRecordRepo 创建上下文压缩记录仓库。
func NewContextRecordRepo(db *database.DB) *ContextRecordRepo {
	return &ContextRecordRepo{db: db}
}

// Save 在单个事务内写入压缩运行记录与原始/压缩/摘要快照。
func (r *ContextRecordRepo) Save(ctx context.Context, in types.ContextCommitInput) (*types.ContextCommitRecord, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("context compression repository unavailable")
	}
	if in.RequestID == "" {
		return nil, errors.New("request_id is required")
	}
	if in.Status == "" {
		return nil, errors.New("status is required")
	}

	tenantID := in.TenantID
	if tenantID == "" {
		tenantID = defaultTenantID
	}

	budgetJSON, err := jsonOrEmptyObject(in.Budget)
	if err != nil {
		return nil, fmt.Errorf("marshal compression budget: %w", err)
	}
	policyJSON, err := jsonOrEmptyObject(in.Policy)
	if err != nil {
		return nil, fmt.Errorf("marshal compression policy: %w", err)
	}
	warningsJSON, err := json.Marshal(stringsOrEmpty(in.Warnings))
	if err != nil {
		return nil, fmt.Errorf("marshal compression warnings: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin context compression tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	requestRecordID, err := ensureRequestRecord(ctx, tx, in.RequestID, tenantID)
	if err != nil {
		return nil, err
	}

	// request_record_id 存 request_records.id（UUID），业务层 request_id（TEXT）需先经 ensureRequestRecord 映射。
	const insertRun = `
		INSERT INTO context_compression_runs (
			request_record_id, tenant_id, model_id, status,
			original_tokens, compressed_tokens, saved_tokens, saving_ratio,
			budget, policy,
			summarized, summary_tokens, summary_model,
			summary_input_tokens, summary_output_tokens, summary_cost,
			summary_duration_ms, summarized_messages,
			warnings, rollback_reason, duration_ms
		) VALUES (
			$1, $2, NULLIF($3, ''), $4,
			$5, $6, $7, $8,
			$9::jsonb, $10::jsonb,
			$11, $12, NULLIF($13, ''),
			$14, $15, $16,
			$17, $18,
			$19::jsonb, NULLIF($20, ''), $21
		)
		RETURNING id::text, created_at`

	rec := &types.ContextCommitRecord{
		RequestID:           in.RequestID,
		RequestRecordID:     requestRecordID,
		ModelID:             in.ModelID,
		Status:              in.Status,
		OriginalTokens:      in.OriginalTokens,
		CompressedTokens:    in.CompressedTokens,
		SavedTokens:         in.SavedTokens,
		SavingRatio:         in.SavingRatio,
		Summarized:          in.Summarized,
		SummaryTokens:       in.SummaryTokens,
		SummaryModel:        in.SummaryModel,
		SummaryInputTokens:  in.SummaryInputTokens,
		SummaryOutputTokens: in.SummaryOutputTokens,
		SummaryCost:         in.SummaryCost,
		SummaryDurationMs:   in.SummaryDurationMs,
		SummarizedMessages:  in.SummarizedMessages,
		Warnings:            in.Warnings,
		RollbackReason:      in.RollbackReason,
		DurationMs:          in.DurationMs,
	}
	_ = json.Unmarshal(budgetJSON, &rec.Budget)
	_ = json.Unmarshal(policyJSON, &rec.Policy)

	err = tx.QueryRowContext(ctx, insertRun,
		requestRecordID, tenantID, in.ModelID, in.Status,
		in.OriginalTokens, in.CompressedTokens, in.SavedTokens, in.SavingRatio,
		string(budgetJSON), string(policyJSON),
		in.Summarized, in.SummaryTokens, in.SummaryModel,
		in.SummaryInputTokens, in.SummaryOutputTokens, in.SummaryCost,
		in.SummaryDurationMs, in.SummarizedMessages,
		string(warningsJSON), in.RollbackReason, in.DurationMs,
	).Scan(&rec.ID, &rec.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert context_compression_runs: %w", err)
	}

	const insertSnapshot = `
		INSERT INTO context_compression_snapshots (
			compression_id, version_type, content_hash, content
		) VALUES ($1, $2, $3, $4)
		ON CONFLICT (compression_id, version_type) DO NOTHING`

	snapshots := []struct {
		versionType string
		content     string
	}{
		{"original", in.OriginalSnapshot},
		{"compressed", in.CompressedSnapshot},
		{"summary", in.SummarySnapshot},
	}
	for _, snap := range snapshots {
		if snap.content == "" {
			continue
		}
		hash := sha256.Sum256([]byte(snap.content))
		if _, err := tx.ExecContext(ctx, insertSnapshot,
			rec.ID, snap.versionType, hex.EncodeToString(hash[:]), snap.content,
		); err != nil {
			return nil, fmt.Errorf("insert context compression snapshot (%s): %w", snap.versionType, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit context compression record: %w", err)
	}
	return rec, nil
}

// GetByID 查询压缩运行记录与全部快照。
func (r *ContextRecordRepo) GetByID(ctx context.Context, id string) (*types.ContextCommitDetail, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("context compression repository unavailable")
	}

	const runQuery = `
		SELECT r.id::text, rr.id::text, rr.request_id, COALESCE(r.model_id, ''), r.status,
		       r.original_tokens, r.compressed_tokens, r.saved_tokens, r.saving_ratio,
		       r.budget, r.policy,
		       r.summarized, r.summary_tokens, COALESCE(r.summary_model, ''),
		       r.summary_input_tokens, r.summary_output_tokens, r.summary_cost,
		       r.summary_duration_ms, r.summarized_messages,
		       r.warnings, COALESCE(r.rollback_reason, ''), r.duration_ms,
		       COALESCE(r.tenant_id::text, ''), r.created_at
		FROM context_compression_runs r
		JOIN request_records rr ON rr.id = r.request_record_id
		WHERE r.id = $1`

	rec := &types.ContextCommitRecord{}
	var budgetRaw, policyRaw, warningsRaw []byte
	err := r.db.QueryRowContext(ctx, runQuery, id).Scan(
		&rec.ID, &rec.RequestRecordID, &rec.RequestID, &rec.ModelID, &rec.Status,
		&rec.OriginalTokens, &rec.CompressedTokens, &rec.SavedTokens, &rec.SavingRatio,
		&budgetRaw, &policyRaw,
		&rec.Summarized, &rec.SummaryTokens, &rec.SummaryModel,
		&rec.SummaryInputTokens, &rec.SummaryOutputTokens, &rec.SummaryCost,
		&rec.SummaryDurationMs, &rec.SummarizedMessages,
		&warningsRaw, &rec.RollbackReason, &rec.DurationMs, &rec.TenantID, &rec.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.ErrNotFound, "context compression record not found", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("query context_compression_runs: %w", err)
	}
	if len(budgetRaw) > 0 {
		_ = json.Unmarshal(budgetRaw, &rec.Budget)
	}
	if len(policyRaw) > 0 {
		_ = json.Unmarshal(policyRaw, &rec.Policy)
	}
	if len(warningsRaw) > 0 {
		_ = json.Unmarshal(warningsRaw, &rec.Warnings)
	}

	const snapshotQuery = `
		SELECT version_type, content_hash, content, created_at
		FROM context_compression_snapshots
		WHERE compression_id = $1
		ORDER BY version_type`

	rows, err := r.db.QueryContext(ctx, snapshotQuery, id)
	if err != nil {
		return nil, fmt.Errorf("query context compression snapshots: %w", err)
	}
	defer rows.Close()

	detail := &types.ContextCommitDetail{Run: rec}
	for rows.Next() {
		var s types.ContextCompressionSnapshot
		if err := rows.Scan(&s.VersionType, &s.ContentHash, &s.Content, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan context compression snapshot: %w", err)
		}
		detail.Snapshots = append(detail.Snapshots, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate context compression snapshots: %w", err)
	}
	return detail, nil
}

// jsonOrEmptyObject 校验并规范化 JSON 原文；空值回退为 {}。
func jsonOrEmptyObject(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 {
		return []byte("{}"), nil
	}
	if !json.Valid(raw) {
		return nil, errors.New("invalid JSON payload")
	}
	return raw, nil
}

func stringsOrEmpty(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
