// Package evaluator 实现 Prompt 优化的净收益计算（P1-7）。
// 纯函数、无 DB/网络依赖；口径见 docs/05-prompt/09-Prompt优化收益计算规范.md。
package evaluator

import "math"

// Benefit 是一次 Prompt 优化的三元组收益。
type Benefit struct {
	GrossSaving     float64 `json:"gross_saving"`     // 毛节省：少花的输入 Token 费用
	OptimizationCost float64 `json:"optimization_cost"` // 优化成本：智能优化调用费
	NetSaving       float64 `json:"net_saving"`       // 净收益 = 毛节省 - 优化成本
	Currency        string  `json:"currency"`         // 币种（与价格版本一致）
	PriceSource     string  `json:"price_source"`     // priced | unpriced
}

const defaultCurrency = "USD"

// ComputeBenefit 按 tokens_saved / 输入单价 / 优化成本计算三元组。
//
//	gross_saving = tokens_saved / 1000 × inputPricePer1K
//	net_saving   = gross_saving - optimizationCost
//
// inputPricePer1K <= 0 视为无价格：毛节省记 0，price_source=unpriced，
// 净收益退化为 -optimizationCost（如实呈现"优化反而亏"）。
// 金额保留 8 位小数，与 NUMERIC(20,8) 一致。
func ComputeBenefit(tokensSaved int64, inputPricePer1K, optimizationCost float64) Benefit {
	b := Benefit{
		OptimizationCost: round8(optimizationCost),
		Currency:         defaultCurrency,
		PriceSource:      "priced",
	}
	if inputPricePer1K <= 0 || math.IsNaN(inputPricePer1K) || math.IsInf(inputPricePer1K, 0) {
		b.PriceSource = "unpriced"
		b.NetSaving = round8(-b.OptimizationCost)
		return b
	}
	b.GrossSaving = round8(float64(tokensSaved) / 1000.0 * inputPricePer1K)
	b.NetSaving = round8(b.GrossSaving - b.OptimizationCost)
	return b
}

func round8(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e8) / 1e8
}
