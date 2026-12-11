// Package repository 提供 Quality 模块的数据访问。
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

// Record 是 quality_results 行。
type Record struct {
	ID              string                 `json:"id"`
	RequestRecordID string                 `json:"request_record_id"`
	CallRecordID    string                 `json:"call_record_id"`
	TenantID        string                 `json:"tenant_id,omitempty"`
	ModelID         string                 `json:"model_id,omitempty"`
	Score           float64                `json:"score"`
	Passed          bool                   `json:"passed"`
	FailureCategory qtypes.FailureCategory `json:"failure_category"`
	UpgradeDecision qtypes.UpgradeDecision `json:"upgrade_decision"`
	Details         []qtypes.CheckDetail   `json:"details"`
	DurationMs      int64                  `json:"duration_ms"`
	EvaluatedAt     time.Time              `json:"evaluated_at"`

	// P1-3
	TaskType        string                 `json:"task_type,omitempty"`
	Complexity      string                 `json:"complexity,omitempty"`
	SuggestedAction qtypes.SuggestedAction `json:"suggested_action,omitempty"`
}

// QualityResultRepo 读写 quality_results（TASK-P08-007/009）。
type QualityResultRepo struct {
	db *database.DB
}

func NewQualityResultRepo(db *database.DB) *QualityResultRepo {
	return &QualityResultRepo{db: db}
}

// devTenantID 与 record_repo / cost handler 的默认开发租户一致。
const devTenantID = "00000000-0000-0000-0000-000000000001"

// Insert 写入质量结果；request_record_id / call_record_id 为 NOT NULL，任一为空则跳过。
// TenantID 为空时从 request_records 回查，仍无则落默认租户（tenant_id NOT NULL）。
func (r *QualityResultRepo) Insert(ctx context.Context, rec *Record) error {
	if rec.RequestRecordID == "" || rec.CallRecordID == "" {
		return nil
	}
	if rec.TenantID == "" {
		var tid string
		if err := r.db.QueryRowContext(ctx,
			`SELECT tenant_id::text FROM request_records WHERE id = $1::uuid`,
			rec.RequestRecordID).Scan(&tid); err == nil {
			rec.TenantID = tid
		}
	}
	if rec.TenantID == "" {
		rec.TenantID = devTenantID
	}
	detailsJSON, err := json.Marshal(rec.Details)
	if err != nil {
		return fmt.Errorf("marshal quality details: %w", err)
	}
	if rec.EvaluatedAt.IsZero() {
		rec.EvaluatedAt = time.Now()
	}

	taskType := rec.TaskType
	if taskType == "" {
		taskType = qtypes.TaskTypeGeneral
	}
	const query = `
		INSERT INTO quality_results (
			request_record_id, call_record_id, score, passed,
			failure_category, upgrade_decision, evaluated_at,
			tenant_id, model_id, details, duration_ms,
			task_type, complexity, suggested_action
		) VALUES (
			$1::uuid, $2::uuid, $3, $4,
			NULLIF($5, ''), $6, $7,
			$8::uuid, NULLIF($9, '')::uuid, $10::jsonb, $11,
			$12, $13, $14
		) RETURNING id::text`
	err = r.db.QueryRowContext(ctx, query,
		rec.RequestRecordID, rec.CallRecordID, rec.Score, rec.Passed,
		string(rec.FailureCategory), rec.UpgradeDecision.ColumnValue(), rec.EvaluatedAt,
		nullIfEmpty(rec.TenantID), nullIfEmpty(rec.ModelID), string(detailsJSON), rec.DurationMs,
		taskType, rec.Complexity, rec.SuggestedAction.ColumnValue(),
	).Scan(&rec.ID)
	if err != nil {
		return fmt.Errorf("insert quality result: %w", err)
	}
	return nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

const recordSelect = `
	SELECT q.id::text, q.request_record_id::text, q.call_record_id::text,
	       COALESCE(q.tenant_id::text, ''), COALESCE(q.model_id::text, ''),
	       COALESCE(q.score, 0), q.passed,
	       COALESCE(q.failure_category, ''), q.upgrade_decision,
	       q.details, COALESCE(q.duration_ms, 0), q.evaluated_at`

func scanRecord(scan func(dest ...any) error) (*Record, error) {
	var (
		rec      Record
		detailsB []byte
		decision string
		category string
		score    sql.NullFloat64
	)
	if err := scan(&rec.ID, &rec.RequestRecordID, &rec.CallRecordID,
		&rec.TenantID, &rec.ModelID,
		&score, &rec.Passed,
		&category, &decision,
		&detailsB, &rec.DurationMs, &rec.EvaluatedAt); err != nil {
		return nil, err
	}
	rec.Score = score.Float64
	rec.FailureCategory = qtypes.FailureCategory(category)
	rec.UpgradeDecision = qtypes.DecisionFromColumn(decision)
	if len(detailsB) > 0 {
		_ = json.Unmarshal(detailsB, &rec.Details)
	}
	return &rec, nil
}

// ResultFilter 是管理查询条件。RequestID 同时支持 TEXT request_id 与 UUID request_record_id。
type ResultFilter struct {
	RequestID string
	ModelID   string
	Passed    *bool
	Limit     int
	Offset    int
}

// qualityWhere 从过滤器生成 WHERE 与参数（List/Count 共用）。
func qualityWhere(f ResultFilter) (string, []any) {
	var conds []string
	var args []any
	i := 1
	add := func(cond string, vals ...any) {
		for _, v := range vals {
			cond = strings.Replace(cond, "$?", fmt.Sprintf("$%d", i), 1)
			args = append(args, v)
			i++
		}
		conds = append(conds, cond)
	}
	if f.RequestID != "" {
		add(`(q.request_record_id::text = $? OR q.request_record_id IN
		      (SELECT id FROM request_records WHERE request_id = $?))`, f.RequestID, f.RequestID)
	}
	if f.ModelID != "" {
		add("q.model_id = $?::uuid", f.ModelID)
	}
	if f.Passed != nil {
		add("q.passed = $?", *f.Passed)
	}
	if len(conds) == 0 {
		return "WHERE true", args
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

// Count 返回满足过滤条件的质量结果总数。
func (r *QualityResultRepo) Count(ctx context.Context, f ResultFilter) (int64, error) {
	where, args := qualityWhere(f)
	var n int64
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM quality_results q `+where, args...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count quality results: %w", err)
	}
	return n, nil
}

// List 返回最近的质量结果（时间倒序）。
func (r *QualityResultRepo) List(ctx context.Context, f ResultFilter) ([]*Record, error) {
	where, args := qualityWhere(f)
	limit := "LIMIT 50"
	if f.Limit > 0 {
		limit = fmt.Sprintf("LIMIT %d OFFSET %d", clamp(f.Limit, 1, 200), f.Offset)
	}

	rows, err := r.db.QueryContext(ctx, recordSelect+`
		FROM quality_results q `+where+`
		ORDER BY q.evaluated_at DESC `+limit, args...)
	if err != nil {
		return nil, fmt.Errorf("query quality results: %w", err)
	}
	defer rows.Close()

	var out []*Record
	for rows.Next() {
		rec, err := scanRecord(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan quality result: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ModelAggregate 是单模型的质量聚合。
type ModelAggregate struct {
	ModelID            string         `json:"model_id"`
	Samples            int            `json:"samples"`
	PassRate           float64        `json:"pass_rate"`
	AvgScore           float64        `json:"avg_score"`
	FailuresByCategory map[string]int `json:"failures_by_category"`
}

// AggregateByModel 聚合指定模型最近 window 条结果。无样本时返回 (nil, nil)。
func (r *QualityResultRepo) AggregateByModel(ctx context.Context, modelID string, window int) (*ModelAggregate, error) {
	if window <= 0 {
		window = 50
	}
	agg := &ModelAggregate{ModelID: modelID, FailuresByCategory: map[string]int{}}

	var total sql.NullInt64
	var pass sql.NullInt64
	var avg sql.NullFloat64
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE passed), COALESCE(AVG(score), 0)
		FROM (
			SELECT passed, score,
			       ROW_NUMBER() OVER (ORDER BY evaluated_at DESC) AS rn
			FROM quality_results
			WHERE model_id = $1::uuid
		) t WHERE rn <= $2`, modelID, window).Scan(&total, &pass, &avg)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("aggregate model quality: %w", err)
	}
	if total.Int64 == 0 {
		return nil, nil
	}
	agg.Samples = int(total.Int64)
	agg.PassRate = float64(pass.Int64) / float64(agg.Samples)
	agg.AvgScore = avg.Float64

	rows, err := r.db.QueryContext(ctx, `
		SELECT failure_category, COUNT(*)::int
		FROM (
			SELECT failure_category,
			       ROW_NUMBER() OVER (ORDER BY evaluated_at DESC) AS rn
			FROM quality_results
			WHERE model_id = $1::uuid AND passed = false
		) t WHERE rn <= $2 GROUP BY failure_category`, modelID, window)
	if err != nil {
		return nil, fmt.Errorf("aggregate failure categories: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cat string
		var n int
		if err := rows.Scan(&cat, &n); err != nil {
			return nil, err
		}
		if cat == "" {
			cat = string(qtypes.CategoryUnknown)
		}
		agg.FailuresByCategory[cat] = n
	}
	return agg, rows.Err()
}

// Stats 返回所有有近期记录的模型的聚合概览（最近 500 条窗口内 GROUP BY）。
func (r *QualityResultRepo) Stats(ctx context.Context) ([]*ModelAggregate, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT model_id::text, COUNT(*)::int,
		       COUNT(*) FILTER (WHERE passed)::float / COUNT(*),
		       COALESCE(AVG(score), 0)
		FROM quality_results
		WHERE model_id IS NOT NULL AND evaluated_at > NOW() - INTERVAL '30 days'
		GROUP BY model_id ORDER BY COUNT(*) DESC LIMIT 200`)
	if err != nil {
		return nil, fmt.Errorf("quality stats: %w", err)
	}
	defer rows.Close()

	var out []*ModelAggregate
	for rows.Next() {
		agg := &ModelAggregate{FailuresByCategory: map[string]int{}}
		if err := rows.Scan(&agg.ModelID, &agg.Samples, &agg.PassRate, &agg.AvgScore); err != nil {
			return nil, err
		}
		out = append(out, agg)
	}
	return out, rows.Err()
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
