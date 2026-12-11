// Package iface 定义 Cost 模块对外暴露的接口。
// 由调用方（Application / Router / Dashboard）依赖，Cost 模块实现。
package iface

import (
	"context"

	"github.com/modelflow/modelflow/internal/cost/types"
)

// CostMeter 是用量计量与费用核算接口。
type CostMeter interface {
	// Predict 调用前预估 Token 与费用（用于预算预留和 Router 成本预测）。
	Predict(ctx context.Context, modelID string, inputTokens, outputTokens int) (*types.Prediction, error)

	// Record 调用后记录实际用量与费用，写入 usage_ledger。
	Record(ctx context.Context, in *types.UsageInput) (*types.UsageRecord, error)

	// Query 查询历史账本。
	Query(ctx context.Context, filter types.UsageFilter) ([]*types.UsageRecord, error)

	// Summarize 聚合用量与费用。
	Summarize(ctx context.Context, filter types.UsageFilter) (*types.UsageSummary, error)
}

// PriceManager 是模型价格版本管理接口。
type PriceManager interface {
	Costs(ctx context.Context, modelID string) ([]*types.ModelPrice, error)
	CreatePrice(ctx context.Context, modelID string, inputPrice, outputPrice float64) (*types.ModelPrice, error)
	// CreatePriceWithValues 接受归一化后的每 1K 价格，可单独指定缓存命中价。
	CreatePriceWithValues(ctx context.Context, modelID string, values types.PriceValues) (*types.ModelPrice, error)
}
