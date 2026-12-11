package algorithm

import (
	"context"

	costiface "github.com/modelflow/modelflow/internal/cost/interface"
)

// CostPredictor 封装 Cost 模块的费用预估（TASK-P07-004，价格按 per-1k Token）。
type CostPredictor struct {
	meter costiface.CostMeter
}

func NewCostPredictor(meter costiface.CostMeter) *CostPredictor {
	return &CostPredictor{meter: meter}
}

// Predict 返回预估费用（USD）与价格信息是否可用。
// meter 为 nil 或预估失败时 known=false，调用方在评分中将成本维记为中性满分。
func (p *CostPredictor) Predict(ctx context.Context, modelID string, inputTokens, expectedOutput int) (cost float64, known bool) {
	if p == nil || p.meter == nil || modelID == "" {
		return 0, false
	}
	pred, err := p.meter.Predict(ctx, modelID, inputTokens, expectedOutput)
	if err != nil || pred == nil {
		return 0, false
	}
	return pred.TotalCost, true
}
