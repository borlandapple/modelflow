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
	rtypes "github.com/modelflow/modelflow/internal/router/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// DecisionRepo 读写 router_decisions 决策日志（TASK-P07-010/011）。
type DecisionRepo struct {
	db *database.DB
}

func NewDecisionRepo(db *database.DB) *DecisionRepo {
	return &DecisionRepo{db: db}
}

// Insert 写入一条决策日志并返回生成的 ID。
// request_record_id 与 selected_model_id 为 NOT NULL 列，任一为空则跳过。
func (r *DecisionRepo) Insert(ctx context.Context, d *rtypes.DecisionLog) (string, error) {
	if d.RequestRecordID == "" || d.SelectedModelID == "" {
		return "", nil
	}
	if d.ID == "" {
		d.ID = idgen.New()
	}
	candidatesJSON, err := json.Marshal(d.Candidates)
	if err != nil {
		return "", fmt.Errorf("marshal candidates: %w", err)
	}
	signals := d.Signals
	if signals == nil {
		signals = &rtypes.TaskSignals{}
	}
	signalsJSON, err := json.Marshal(signals)
	if err != nil {
		return "", fmt.Errorf("marshal signals: %w", err)
	}

	// F2-7：tenant_id 非空约束；调用方未带租户时从父 request_records 推导，避免约束冲突 500。
	const query = `
		INSERT INTO router_decisions (
			id, request_record_id, selected_model_id, complexity_level, final_score,
			decision_reason, decided_at, tenant_id, trace_id, prompt_summary,
			candidates, strategy_id, estimated_cost, duration_ms,
			task_score, task_confidence, confidence_level, signal_count, signals,
			bandit_mode, bandit_score
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5,
			$6, $7,
			COALESCE(NULLIF($8, '')::uuid, (SELECT tenant_id FROM request_records WHERE id = $2::uuid)),
			NULLIF($9, ''), $10,
			$11::jsonb, NULLIF($12, '')::uuid, $13, $14,
			NULLIF($15, 0), NULLIF($16, 0), NULLIF($17, ''), $18, $19::jsonb,
			NULLIF($20, ''), NULLIF($21, 0)
		)`

	_, err = r.db.ExecContext(ctx, query,
		d.ID, d.RequestRecordID, d.SelectedModelID, string(d.Complexity), d.FinalScore,
		d.DecisionReason, d.DecidedAt, d.TenantID, d.TraceID, d.PromptSummary,
		string(candidatesJSON), d.StrategyID, d.EstimatedCost, d.DurationMs,
		d.TaskScore, d.TaskConfidence, d.ConfidenceLevel, d.SignalCount, string(signalsJSON),
		d.BanditMode, d.BanditScore,
	)
	if err != nil {
		return "", fmt.Errorf("insert router decision: %w", err)
	}
	return d.ID, nil
}

// DecisionFilter 是管理后台查询条件（TASK-P07-011）。
// TenantID 非空时强制按租户过滤（安全修复：此前决策日志含 prompt_summary 却无租户隔离）。
type DecisionFilter struct {
	RequestRecordID string
	RequestID       string // 业务请求 ID；同时匹配 UUID 形式与 request_records.request_id
	ModelID         string
	TenantID        string
	Complexity      string
	From, To        *time.Time
	Limit, Offset   int
}

type decisionRow struct {
	rtypes.DecisionLog
	candidatesJSON []byte
	signalsJSON    []byte
	strategyID     sql.NullString
	traceID        sql.NullString
	promptSummary  sql.NullString
	tenantID       sql.NullString
	confidenceLvl  sql.NullString
	banditMode     sql.NullString
	taskScore      sql.NullFloat64
	taskConfidence sql.NullFloat64
	banditScore    sql.NullFloat64
}

func (r *DecisionRepo) queryDecisions(ctx context.Context, where string, args []any, orderBy, limit string) ([]*rtypes.DecisionLog, error) {
	query := `
		SELECT id::text, request_record_id::text, selected_model_id::text,
		       complexity_level, COALESCE(final_score, 0), COALESCE(estimated_cost, 0),
		       COALESCE(decision_reason, ''), decided_at,
		       candidates, strategy_id::text, trace_id, prompt_summary, tenant_id::text,
		       COALESCE(duration_ms, 0),
		       task_score, task_confidence, confidence_level, signal_count, signals,
		       bandit_mode, bandit_score
		FROM router_decisions ` + where + ` ` + orderBy + ` ` + limit

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query router decisions: %w", err)
	}
	defer rows.Close()

	var out []*rtypes.DecisionLog
	for rows.Next() {
		var row decisionRow
		if err := rows.Scan(
			&row.ID, &row.RequestRecordID, &row.SelectedModelID,
			&row.Complexity, &row.FinalScore, &row.EstimatedCost,
			&row.DecisionReason, &row.DecidedAt,
			&row.candidatesJSON, &row.strategyID, &row.traceID, &row.promptSummary,
			&row.tenantID, &row.DurationMs,
			&row.taskScore, &row.taskConfidence, &row.confidenceLvl, &row.SignalCount,
			&row.signalsJSON, &row.banditMode, &row.banditScore,
		); err != nil {
			return nil, fmt.Errorf("scan decision: %w", err)
		}
		d := row.DecisionLog
		d.StrategyID = row.strategyID.String
		d.TraceID = row.traceID.String
		d.PromptSummary = row.promptSummary.String
		d.TenantID = row.tenantID.String
		d.ConfidenceLevel = row.confidenceLvl.String
		d.BanditMode = row.banditMode.String
		d.TaskScore = row.taskScore.Float64
		d.TaskConfidence = row.taskConfidence.Float64
		d.BanditScore = row.banditScore.Float64
		if len(row.candidatesJSON) > 0 {
			_ = json.Unmarshal(row.candidatesJSON, &d.Candidates)
		}
		if len(row.signalsJSON) > 0 {
			var signals rtypes.TaskSignals
			if err := json.Unmarshal(row.signalsJSON, &signals); err == nil {
				d.Signals = &signals
			}
		}
		out = append(out, &d)
	}
	return out, rows.Err()
}

// decisionWhere 从过滤器生成 WHERE 子句与参数（List/Count 共用）。
func decisionWhere(f DecisionFilter) (string, []any) {
	var conds []string
	var args []any
	i := 1
	add := func(cond string, vals ...any) {
		rendered := cond
		for range vals {
			rendered = strings.Replace(rendered, "$?", fmt.Sprintf("$%d", i), 1)
			i++
		}
		conds = append(conds, rendered)
		args = append(args, vals...)
	}

	if f.TenantID != "" {
		add("tenant_id = $?::uuid", f.TenantID)
	}
	if f.RequestRecordID != "" {
		add("request_record_id = $?::uuid", f.RequestRecordID)
	}
	if f.RequestID != "" {
		// 与 quality_result_repo 同范式：同时接受 UUID 与业务 request_id。
		add(`(request_record_id::text = $? OR request_record_id IN
		      (SELECT id FROM request_records WHERE request_id = $?))`, f.RequestID, f.RequestID)
	}
	if f.ModelID != "" {
		add("selected_model_id = $?::uuid", f.ModelID)
	}
	if f.Complexity != "" {
		add("complexity_level = $?", f.Complexity)
	}
	if f.From != nil {
		add("decided_at >= $?", *f.From)
	}
	if f.To != nil {
		add("decided_at <= $?", *f.To)
	}
	if len(conds) == 0 {
		return "WHERE true", args
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

// List 按条件分页返回决策日志（时间倒序）。
func (r *DecisionRepo) List(ctx context.Context, f DecisionFilter) ([]*rtypes.DecisionLog, error) {
	where, args := decisionWhere(f)
	limit := "LIMIT 50"
	if f.Limit > 0 {
		limit = fmt.Sprintf("LIMIT %d OFFSET %d", clampDecLimit(f.Limit), f.Offset)
	}
	return r.queryDecisions(ctx, where, args, "ORDER BY decided_at DESC", limit)
}

// Count 返回满足过滤条件的决策总数。
func (r *DecisionRepo) Count(ctx context.Context, f DecisionFilter) (int64, error) {
	where, args := decisionWhere(f)
	var n int64
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM router_decisions `+where, args...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count router decisions: %w", err)
	}
	return n, nil
}

func clampDecLimit(v int) int {
	if v > 500 {
		return 500
	}
	if v < 1 {
		return 1
	}
	return v
}

// Get 按主键返回单条决策；tenantID 非空时同时校验租户归属。
// 未找到或不属于该租户时返回 (nil, nil)。
func (r *DecisionRepo) Get(ctx context.Context, id, tenantID string) (*rtypes.DecisionLog, error) {
	where, args := "WHERE id = $1::uuid", []any{id}
	if tenantID != "" {
		where, args = "WHERE id = $1::uuid AND tenant_id = $2::uuid", []any{id, tenantID}
	}
	out, err := r.queryDecisions(ctx, where, args, "", "LIMIT 1")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out[0], nil
}
