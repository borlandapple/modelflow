// Package repository 提供 Prompt 优化记录与规则配置的数据访问。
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

// defaultTenantID 是 dev 环境默认租户（与 migrations/seed_admin.sql 一致）。
const defaultTenantID = "00000000-0000-0000-0000-000000000001"

// OptimizationRecordRepo 负责 prompt_optimization_runs 与快照表的写入/查询。
type OptimizationRecordRepo struct {
	db *database.DB
}

// NewOptimizationRecordRepo 创建优化记录仓库。
func NewOptimizationRecordRepo(db *database.DB) *OptimizationRecordRepo {
	return &OptimizationRecordRepo{db: db}
}

// Save 在单个事务内写入运行记录与原始/优化快照。
func (r *OptimizationRecordRepo) Save(ctx context.Context, in types.RecordInput) (*types.Record, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("prompt optimization repository unavailable")
	}
	if in.RequestID == "" {
		return nil, errors.New("request_id is required")
	}

	tenantID := in.TenantID
	if tenantID == "" {
		tenantID = defaultTenantID
	}

	metadata, err := json.Marshal(metadataOrEmpty(in.Metadata))
	if err != nil {
		return nil, fmt.Errorf("marshal optimization metadata: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin optimization tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	requestRecordID, err := ensureRequestRecord(ctx, tx, in.RequestID, tenantID)
	if err != nil {
		return nil, err
	}

	const insertRun = `
		INSERT INTO prompt_optimization_runs (
			request_record_id, run_type, original_tokens, optimized_tokens, tokens_saved,
			optimization_cost, status, tenant_id, model_id, rule_version,
			validation_status, rollback_reason, metadata, duration_ms
	) VALUES (
		$1, 'rule', $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9,
		$10, NULLIF($11, ''), $12::jsonb, $13
	)
	RETURNING id::text, created_at`

	rec := &types.Record{
		RequestID:        in.RequestID,
		RequestRecordID:  requestRecordID,
		Status:           in.Status,
		OriginalTokens:   in.OriginalTokens,
		OptimizedTokens:  in.OptimizedTokens,
		TokensSaved:      in.OriginalTokens - in.OptimizedTokens,
		OptimizationCost: in.OptimizationCost,
		RuleVersion:      in.RuleVersion,
		ValidationStatus: in.ValidationStatus,
		RollbackReason:   in.RollbackReason,
		DurationMs:       in.DurationMs,
		Metadata:         in.Metadata,
	}

	err = tx.QueryRowContext(ctx, insertRun,
		requestRecordID, in.OriginalTokens, in.OptimizedTokens, rec.TokensSaved,
		in.OptimizationCost, in.Status, tenantID, in.ModelID, in.RuleVersion,
		in.ValidationStatus, in.RollbackReason, string(metadata), in.DurationMs,
	).Scan(&rec.ID, &rec.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert prompt_optimization_runs: %w", err)
	}

	const insertSnapshot = `
		INSERT INTO prompt_optimization_snapshots (
			optimization_id, version_type, content_hash, content
		) VALUES ($1, $2, $3, $4)`

	for _, snap := range []struct {
		versionType string
		content     string
	}{
		{"original", in.OriginalSnapshot},
		{"optimized", in.OptimizedSnapshot},
	} {
		hash := sha256.Sum256([]byte(snap.content))
		if _, err := tx.ExecContext(ctx, insertSnapshot,
			rec.ID, snap.versionType, hex.EncodeToString(hash[:]), snap.content,
		); err != nil {
			return nil, fmt.Errorf("insert prompt snapshot (%s): %w", snap.versionType, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit optimization record: %w", err)
	}
	return rec, nil
}

// GetByID 查询运行记录与双快照。
func (r *OptimizationRecordRepo) GetByID(ctx context.Context, id string) (*types.RecordDetail, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("prompt optimization repository unavailable")
	}

	const runQuery = `
		SELECT r.id::text, r.request_record_id::text, rr.request_id, r.status,
		       COALESCE(r.original_tokens, 0), COALESCE(r.optimized_tokens, 0),
		       COALESCE(r.tokens_saved, 0), COALESCE(r.optimization_cost, 0),
		       COALESCE(r.rule_version, ''),
		       COALESCE(r.validation_status, ''), COALESCE(r.rollback_reason, ''),
		       COALESCE(r.duration_ms, 0), COALESCE(r.tenant_id::text, ''), COALESCE(r.metadata, '{}'::jsonb), r.created_at
		FROM prompt_optimization_runs r
		JOIN request_records rr ON rr.id = r.request_record_id
		WHERE r.id = $1`

	rec := &types.Record{}
	var meta []byte
	err := r.db.QueryRowContext(ctx, runQuery, id).Scan(
		&rec.ID, &rec.RequestRecordID, &rec.RequestID, &rec.Status,
		&rec.OriginalTokens, &rec.OptimizedTokens, &rec.TokensSaved, &rec.OptimizationCost,
		&rec.RuleVersion, &rec.ValidationStatus, &rec.RollbackReason,
		&rec.DurationMs, &rec.TenantID, &meta, &rec.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.ErrNotFound, "optimization record not found", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("query prompt_optimization_runs: %w", err)
	}
	if len(meta) > 0 {
		_ = json.Unmarshal(meta, &rec.Metadata)
	}
	applyBenefitMetadata(rec)

	const snapshotQuery = `
		SELECT version_type, content_hash, content, created_at
		FROM prompt_optimization_snapshots
		WHERE optimization_id = $1
		ORDER BY version_type`

	rows, err := r.db.QueryContext(ctx, snapshotQuery, id)
	if err != nil {
		return nil, fmt.Errorf("query prompt snapshots: %w", err)
	}
	defer rows.Close()

	detail := &types.RecordDetail{Run: rec}
	for rows.Next() {
		var s types.Snapshot
		if err := rows.Scan(&s.VersionType, &s.ContentHash, &s.Content, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan prompt snapshot: %w", err)
		}
		detail.Snapshots = append(detail.Snapshots, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate prompt snapshots: %w", err)
	}
	return detail, nil
}

// List 分页返回运行记录概要（不含快照正文，P09 优化记录列表页）。
func (r *OptimizationRecordRepo) List(ctx context.Context, limit, offset int) ([]*types.Record, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("prompt optimization repository unavailable")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	const query = `
		SELECT r.id::text, r.request_record_id::text, rr.request_id, r.status,
		       COALESCE(r.original_tokens, 0), COALESCE(r.optimized_tokens, 0),
		       COALESCE(r.tokens_saved, 0), COALESCE(r.optimization_cost, 0),
		       COALESCE(r.rule_version, ''),
		       COALESCE(r.validation_status, ''), COALESCE(r.rollback_reason, ''),
		       COALESCE(r.duration_ms, 0), COALESCE(r.metadata, '{}'::jsonb), r.created_at
		FROM prompt_optimization_runs r
		JOIN request_records rr ON rr.id = r.request_record_id
		ORDER BY r.created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := r.db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list prompt_optimization_runs: %w", err)
	}
	defer rows.Close()

	var out []*types.Record
	for rows.Next() {
		rec := &types.Record{}
		var meta []byte
		if err := rows.Scan(
			&rec.ID, &rec.RequestRecordID, &rec.RequestID, &rec.Status,
			&rec.OriginalTokens, &rec.OptimizedTokens, &rec.TokensSaved, &rec.OptimizationCost,
			&rec.RuleVersion, &rec.ValidationStatus, &rec.RollbackReason,
			&rec.DurationMs, &meta, &rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan optimization run: %w", err)
		}
		if len(meta) > 0 {
			_ = json.Unmarshal(meta, &rec.Metadata)
		}
		applyBenefitMetadata(rec)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ensureRequestRecord 复用已存在的 request_record，否则补建一条。
func ensureRequestRecord(ctx context.Context, tx *sql.Tx, requestID, tenantID string) (string, error) {
	const query = `
		INSERT INTO request_records (tenant_id, request_id, status, started_at, completed_at)
		VALUES ($1, $2, 'succeeded', NOW(), NOW())
		ON CONFLICT (request_id) DO UPDATE SET status = request_records.status
		RETURNING id::text`

	var id string
	if err := tx.QueryRowContext(ctx, query, tenantID, requestID).Scan(&id); err != nil {
		return "", fmt.Errorf("ensure request record: %w", err)
	}
	return id, nil
}

func metadataOrEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// applyBenefitMetadata 从 metadata.benefit 回填 P1-7 三元组到 Record 顶层字段，
// 老记录无 benefit 时保持 0（不破坏兼容性）。
func applyBenefitMetadata(rec *types.Record) {
	benefit, ok := rec.Metadata["benefit"].(map[string]any)
	if !ok {
		return
	}
	if v, ok := benefit["gross_saving"].(float64); ok {
		rec.GrossSaving = v
	}
	if v, ok := benefit["net_saving"].(float64); ok {
		rec.NetSaving = v
	}
	if v, ok := benefit["currency"].(string); ok {
		rec.Currency = v
	}
	// optimization_cost 以独立列为准；列缺失时用车快照兜底。
	if rec.OptimizationCost == 0 {
		if v, ok := benefit["optimization_cost"].(float64); ok {
			rec.OptimizationCost = v
		}
	}
}
