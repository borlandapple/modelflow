// Package service 实现 Cost 模块的价格计算与用量记账。
package service

import (
	"math"

	"github.com/modelflow/modelflow/internal/cost/types"
)

// amountScale 与数据库 NUMERIC(20, 8) 的小数位保持一致。
const amountScale = 1e8

// Round8 将金额四舍五入到 8 位小数，避免浮点误差进入账本。
func Round8(v float64) float64 {
	return math.Round(v*amountScale) / amountScale
}

// Compute 根据价格版本与 Token 用量计算费用（不含缓存命中）。
func Compute(inputTokens, outputTokens int64, p *types.ModelPrice) types.Cost {
	return ComputeWithCache(inputTokens, outputTokens, 0, p)
}

// ComputeWithCache 根据价格版本与 Token 用量计算费用，区分缓存命中输入。
//
// 公式：Token/1000 × 每 1K 价格 = 费用；input_tokens 中属于缓存命中的部分
// 按 CachedPricePer1K 核算，其余按 InputPricePer1K 核算，两者之和仍计入
// InputCost，保持预算/账本汇总口径不变。缓存价未配置（nil）时回退到输入价，
// 避免漏配价格导致费用被低估；显式 0 表示缓存命中免费。
// 模型没有价格记录时视为免费（本地模型），返回零费用。
func ComputeWithCache(inputTokens, outputTokens, cachedTokens int64, p *types.ModelPrice) types.Cost {
	if p == nil {
		return types.Cost{}
	}
	if inputTokens < 0 {
		inputTokens = 0
	}
	if outputTokens < 0 {
		outputTokens = 0
	}
	if cachedTokens < 0 {
		cachedTokens = 0
	}
	if cachedTokens > inputTokens {
		cachedTokens = inputTokens
	}

	cachedPrice := p.InputPricePer1K
	if p.CachedPricePer1K != nil {
		cachedPrice = *p.CachedPricePer1K
	}
	billableInput := inputTokens - cachedTokens
	inputCost := Round8(float64(billableInput)/1000*p.InputPricePer1K +
		float64(cachedTokens)/1000*cachedPrice)
	outputCost := Round8(float64(outputTokens) / 1000 * p.OutputPricePer1K)

	return types.Cost{
		InputCost:  inputCost,
		OutputCost: outputCost,
		TotalCost:  Round8(inputCost + outputCost),
	}
}
