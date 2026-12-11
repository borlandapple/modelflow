// Package service 实现 Cost 模块的价格计算与用量记账。
package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"

	"github.com/modelflow/modelflow/internal/cost/repository"
	"github.com/modelflow/modelflow/internal/cost/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// Meter 是 Cost 模块对外提供的计量实现（实现 cost/interface.CostMeter）。
type Meter struct {
	prices *repository.ModelPriceRepo
	ledger *repository.UsageLedgerRepo
}

// NewMeter 创建计量服务。
func NewMeter(prices *repository.ModelPriceRepo, ledger *repository.UsageLedgerRepo) *Meter {
	return &Meter{prices: prices, ledger: ledger}
}

// Predict 调用前预估：按当前生效价格计算预估费用。
// 不写入账本，仅用于预算预留与路由成本预测。
func (m *Meter) Predict(ctx context.Context, modelID string, inputTokens, outputTokens int) (*types.Prediction, error) {
	if inputTokens < 0 || outputTokens < 0 {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "token counts must be non-negative", nil)
	}

	price, err := m.prices.GetEffective(ctx, modelID)
	if err != nil {
		return nil, err
	}
	// F2-11：无价格的云端模型会静默免费并跳过预算，记 warning 便于运维发现漏配价格。
	if price == nil {
		slog.Warn("model has no effective price; usage will be free",
			"model_id", modelID, "hint", "configure a price via /api/v1/models/{id}/prices for paid providers")
	}
	cost := Compute(int64(inputTokens), int64(outputTokens), price)

	pred := &types.Prediction{
		ModelID:      modelID,
		InputTokens:  int64(inputTokens),
		OutputTokens: int64(outputTokens),
		TotalTokens:  int64(inputTokens + outputTokens),
		InputCost:    cost.InputCost,
		OutputCost:   cost.OutputCost,
		TotalCost:    cost.TotalCost,
		Precision:    types.PrecisionEstimated,
	}
	if price != nil {
		id := price.ID
		pred.PriceVersionID = &id
	}
	return pred, nil
}

// Record 写入 usage_ledger。
//
// 出于「计量失败不阻塞用户响应」的原则，调用方应将其视为 best-effort；
// 但本方法仍返回错误，便于上层记录并进入后续补偿。
func (m *Meter) Record(ctx context.Context, in *types.UsageInput) (*types.UsageRecord, error) {
	if in.RequestID == "" || in.CallRecordID == "" || in.ModelID == "" || in.ProviderID == "" {
		return nil, apperrors.New(apperrors.ErrInvalidParam,
			"request_id, call_record_id, model_id and provider_id are required", nil)
	}
	if in.TokenPrecision == "" {
		in.TokenPrecision = types.PrecisionEstimated
	}
	// 缓存命中 Token 是 input_tokens 的子集；上游异常值在这里收紧，保证账本口径一致。
	if in.CachedTokens < 0 {
		in.CachedTokens = 0
	}
	if in.CachedTokens > in.InputTokens {
		in.CachedTokens = in.InputTokens
	}

	price, err := m.prices.GetEffective(ctx, in.ModelID)
	if err != nil {
		return nil, err
	}
	if price == nil {
		slog.Warn("usage recorded with no effective price (free)",
			"model_id", in.ModelID, "provider_id", in.ProviderID,
			"hint", "paid provider model is missing a price; cost will be under-reported")
	}
	cost := ComputeWithCache(in.InputTokens, in.OutputTokens, in.CachedTokens, price)

	var priceVersionID *string
	if price != nil {
		id := price.ID
		priceVersionID = &id
	}

	rec, err := m.ledger.Insert(ctx, in, cost, priceVersionID)
	if err != nil {
		return nil, fmt.Errorf("record usage: %w", err)
	}
	if rec == nil {
		slog.Debug("usage already recorded for call", "call_record_id", in.CallRecordID)
	}
	return rec, nil
}

// CountUsage 返回账本明细总数（分页用）。
func (m *Meter) CountUsage(ctx context.Context, filter types.UsageFilter) (int64, error) {
	return m.ledger.Count(ctx, filter)
}

// Query 查询账本明细。
func (m *Meter) Query(ctx context.Context, filter types.UsageFilter) ([]*types.UsageRecord, error) {
	return m.ledger.List(ctx, filter)
}

// Summarize 聚合账本用量与费用。
func (m *Meter) Summarize(ctx context.Context, filter types.UsageFilter) (*types.UsageSummary, error) {
	return m.ledger.Summarize(ctx, filter)
}

// Trend 按 hour|day 粒度聚合用量趋势（P09 Dashboard）。
func (m *Meter) Trend(ctx context.Context, filter types.UsageFilter, granularity string) ([]*types.TrendBucket, error) {
	return m.ledger.Trend(ctx, filter, granularity)
}

// Costs 返回模型价格版本历史。
func (m *Meter) Costs(ctx context.Context, modelID string) ([]*types.ModelPrice, error) {
	return m.prices.ListByModel(ctx, modelID)
}

// CreatePrice 新增价格版本（未配置缓存命中价）。
func (m *Meter) CreatePrice(ctx context.Context, modelID string, inputPrice, outputPrice float64) (*types.ModelPrice, error) {
	if inputPrice < 0 || outputPrice < 0 {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "prices must be non-negative", nil)
	}
	if modelID == "" {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "model_id is required", nil)
	}
	return m.prices.CreateVersion(ctx, modelID, inputPrice, outputPrice)
}

// CreatePriceWithValues 新增价格版本，支持独立配置缓存命中价。
// v 中的金额必须是归一化后的每 1K 口径（见 ParsePriceInput）。
func (m *Meter) CreatePriceWithValues(ctx context.Context, modelID string, v types.PriceValues) (*types.ModelPrice, error) {
	if modelID == "" {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "model_id is required", nil)
	}
	for _, x := range []float64{v.Input, v.Output, v.Cached} {
		if x < 0 || math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, apperrors.New(apperrors.ErrInvalidParam, "prices must be finite non-negative numbers", nil)
		}
	}
	var cached *float64
	if v.CachedSet {
		x := v.Cached
		cached = &x
	}
	return m.prices.CreateVersionWithCache(ctx, modelID, v.Input, v.Output, cached)
}
