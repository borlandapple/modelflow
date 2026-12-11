// Package repository 提供 Cost 模块的数据访问。
package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/modelflow/modelflow/internal/cost/types"
	"github.com/modelflow/modelflow/internal/database"
)

// UsageLedgerRepo 负责 usage_ledger 的写入与查询。
type UsageLedgerRepo struct {
	db *database.DB
}

// NewUsageLedgerRepo 创建用量账本仓库。
func NewUsageLedgerRepo(db *database.DB) *UsageLedgerRepo {
	return &UsageLedgerRepo{db: db}
}

// Insert 原子写入一条账本记录。
//
// 幂等性：call_record_id 上有唯一索引，重复写入同一 Provider 调用不会产生重复记录。
// 返回值 nil 表示「已存在或写入成功」。
func (r *UsageLedgerRepo) Insert(ctx context.Context, in *types.UsageInput, cost types.Cost, priceVersionID *string) (*types.UsageRecord, error) {
	const insert = `
		INSERT INTO usage_ledger (
			request_record_id, call_record_id, tenant_id, model_id, provider_id,
			input_tokens, output_tokens, total_tokens, cached_tokens, token_precision,
			input_cost, output_cost, total_cost, optimization_cost, price_version_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (call_record_id) DO NOTHING
		RETURNING id::text, recorded_at`

	rec := &types.UsageRecord{
		RequestID:      in.RequestID,
		CallRecordID:   in.CallRecordID,
		TenantID:       in.TenantID,
		ModelID:        in.ModelID,
		ProviderID:     in.ProviderID,
		InputTokens:    in.InputTokens,
		OutputTokens:   in.OutputTokens,
		TotalTokens:    in.TotalTokens,
		CachedTokens:   in.CachedTokens,
		TokenPrecision: in.TokenPrecision,
		InputCost:      cost.InputCost,
		OutputCost:     cost.OutputCost,
		TotalCost:      cost.TotalCost,
		OptimizationCost: in.OptimizationCost,
		PriceVersionID: priceVersionID,
	}

	err := r.db.QueryRowContext(ctx, insert,
		in.RequestID, in.CallRecordID, in.TenantID, in.ModelID, in.ProviderID,
		in.InputTokens, in.OutputTokens, in.TotalTokens, in.CachedTokens, in.TokenPrecision,
		cost.InputCost, cost.OutputCost, cost.TotalCost, in.OptimizationCost, priceVersionID,
	).Scan(&rec.ID, &rec.RecordedAt)
	if err == sql.ErrNoRows {
		// ON CONFLICT DO NOTHING：该 Provider 调用已记账，视为成功。
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("insert usage_ledger: %w", err)
	}
	return rec, nil
}

// List 按条件查询账本记录（按记录时间倒序）。
func (r *UsageLedgerRepo) List(ctx context.Context, f types.UsageFilter) ([]*types.UsageRecord, error) {
	where, args := buildFilter(f)
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	args = append(args, f.Limit, f.Offset)

	query := `
		SELECT id::text, request_record_id::text, call_record_id::text, tenant_id::text,
		       model_id::text, provider_id::text, input_tokens, output_tokens, total_tokens,
		       cached_tokens, token_precision, input_cost, output_cost, total_cost,
		       optimization_cost, price_version_id, recorded_at
		FROM usage_ledger` + where + `
		ORDER BY recorded_at DESC
		LIMIT $` + placeholder(len(args)-1) + ` OFFSET $` + placeholder(len(args))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list usage_ledger: %w", err)
	}
	defer rows.Close()

	var records []*types.UsageRecord
	for rows.Next() {
		rec, err := scanUsage(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

// Count 返回满足过滤条件的账本记录总数（分页用）。
func (r *UsageLedgerRepo) Count(ctx context.Context, f types.UsageFilter) (int64, error) {
	where, args := buildFilter(f)
	var n int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM usage_ledger`+where, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count usage_ledger: %w", err)
	}
	return n, nil
}

// Summarize 聚合账本用量与费用。
func (r *UsageLedgerRepo) Summarize(ctx context.Context, f types.UsageFilter) (*types.UsageSummary, error) {
	where, args := buildFilter(f)

	query := `
		SELECT COUNT(*), COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
		       COALESCE(SUM(total_tokens), 0), COALESCE(SUM(cached_tokens), 0),
		       COALESCE(SUM(input_cost), 0), COALESCE(SUM(output_cost), 0),
		       COALESCE(SUM(total_cost), 0), COALESCE(SUM(optimization_cost), 0)
		FROM usage_ledger` + where

	s := &types.UsageSummary{}
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&s.Records, &s.InputTokens, &s.OutputTokens, &s.TotalTokens, &s.CachedTokens,
		&s.InputCost, &s.OutputCost, &s.TotalCost, &s.OptimizationCost,
	); err != nil {
		return nil, fmt.Errorf("summarize usage_ledger: %w", err)
	}
	return s, nil
}

// Trend 按时间粒度（hour|day）聚合用量趋势。granularity 白名单校验后才拼入 SQL。
func (r *UsageLedgerRepo) Trend(ctx context.Context, f types.UsageFilter, granularity string) ([]*types.TrendBucket, error) {
	if granularity != "hour" && granularity != "day" {
		return nil, fmt.Errorf("invalid granularity: %s", granularity)
	}
	where, args := buildFilter(f)

	query := `
		SELECT date_trunc('` + granularity + `', recorded_at) AS bucket, COUNT(*),
		       COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
		       COALESCE(SUM(total_tokens), 0), COALESCE(SUM(total_cost), 0)
		FROM usage_ledger` + where + `
		GROUP BY bucket ORDER BY bucket`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("trend usage_ledger: %w", err)
	}
	defer rows.Close()

	var out []*types.TrendBucket
	for rows.Next() {
		b := &types.TrendBucket{}
		if err := rows.Scan(&b.Bucket, &b.Requests, &b.InputTokens, &b.OutputTokens,
			&b.TotalTokens, &b.TotalCost); err != nil {
			return nil, fmt.Errorf("scan trend bucket: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func buildFilter(f types.UsageFilter) (string, []any) {
	var conds []string
	var args []any

	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, fmt.Sprintf(cond, placeholder(len(args))))
	}

	if f.TenantID != "" {
		add("tenant_id = $%s", f.TenantID)
	}
	if f.ModelID != "" {
		add("model_id = $%s", f.ModelID)
	}
	if f.ProviderID != "" {
		add("provider_id = $%s", f.ProviderID)
	}
	if f.StartTime != nil {
		add("recorded_at >= $%s", *f.StartTime)
	}
	if f.EndTime != nil {
		add("recorded_at <= $%s", *f.EndTime)
	}

	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func placeholder(n int) string {
	return fmt.Sprintf("%d", n)
}

func scanUsage(s rowScanner) (*types.UsageRecord, error) {
	rec := &types.UsageRecord{}
	var priceVersionID sql.NullString
	err := s.Scan(
		&rec.ID, &rec.RequestID, &rec.CallRecordID, &rec.TenantID,
		&rec.ModelID, &rec.ProviderID, &rec.InputTokens, &rec.OutputTokens, &rec.TotalTokens,
		&rec.CachedTokens, &rec.TokenPrecision, &rec.InputCost, &rec.OutputCost, &rec.TotalCost,
		&rec.OptimizationCost, &priceVersionID, &rec.RecordedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("scan usage_ledger: %w", err)
	}
	if priceVersionID.Valid {
		id := priceVersionID.String
		rec.PriceVersionID = &id
	}
	return rec, nil
}
