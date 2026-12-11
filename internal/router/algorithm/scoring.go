package algorithm

import (
	"math"
	"sort"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// CandidateMetrics 是单候选的原始评分输入。
type CandidateMetrics struct {
	ModelID string
	// Quality 为 0-100 的绝对分（策略静态分）。
	Quality float64
	// Cost 为预估费用（USD），越低越好。
	Cost float64
	// CostKnown 标记是否有价格信息；false 时成本维按同等处理。
	CostKnown bool
	// LatencyMs 为预估延迟，越低越好。
	LatencyMs int64
	// Reliability 为 0-1 成功率。
	Reliability float64
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func clamp0100(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 100 {
		return 100
	}
	return x
}

// Score 计算单候选四维归一化评分与加权总分（TASK-P07-007）。
// 归一化规则：quality/reliability 为绝对分；cost/latency 在候选集合内反向归一
// （越低越好），全同值或单候选时记 100。
func Score(m CandidateMetrics, all []CandidateMetrics, w rtypes.StrategyWeights) rtypes.ScoreBreakdown {
	sb := rtypes.ScoreBreakdown{
		Quality:     clamp0100(m.Quality),
		Reliability: clamp01(m.Reliability) * 100,
		Latency:     invertedScore(float64(m.LatencyMs), all, func(c CandidateMetrics) (float64, bool) { return float64(c.LatencyMs), true }),
	}
	if m.CostKnown {
		sb.Cost = invertedScore(m.Cost, all, func(c CandidateMetrics) (float64, bool) { return c.Cost, c.CostKnown })
	} else {
		sb.Cost = 100 // 无价格信息：成本维记中性满分
	}
	sb.Total = w.Quality*sb.Quality + w.Cost*sb.Cost + w.Latency*sb.Latency + w.Reliability*sb.Reliability
	return sb
}

// taskWeightShift 是 Score 对权重的最大调整幅度（±15% 质量权重）。
const taskWeightShift = 0.15

// trivialCostShift 是 trivial 任务的固定成本偏置：不依赖 8 维置信度，
// 因为 trivial 由五信号硬判定（signals=0），规则评分置信度天然极低（~0.14），
// 若沿用置信度折扣，简单任务会几乎不调整权重而按质量分首选云模型。
const trivialCostShift = 0.15

// AdjustWeightsForComplexity 在 AdjustWeightsForTask 之上增加复杂度等级判定：
// trivial 任务强制成本/延迟优先（固定偏置，不受置信度折扣）；
// 其余等级保持原有 score×confidence 逻辑，complex 升云由 service 层独立处理。
func AdjustWeightsForComplexity(w rtypes.StrategyWeights, level rtypes.Complexity,
	score, confidence float64) rtypes.StrategyWeights {
	if level != rtypes.ComplexityTrivial {
		return AdjustWeightsForTask(w, score, confidence)
	}
	w.Quality -= trivialCostShift
	w.Cost += trivialCostShift * 2 / 3
	w.Latency += trivialCostShift * 1 / 3
	w.Quality = math.Max(0, w.Quality)
	w.Cost = math.Max(0, w.Cost)
	w.Latency = math.Max(0, w.Latency)
	sum := w.Quality + w.Cost + w.Latency + w.Reliability
	if sum <= 0 {
		return rtypes.DefaultWeights()
	}
	w.Quality /= sum
	w.Cost /= sum
	w.Latency /= sum
	w.Reliability /= sum
	return w
}

// AdjustWeightsForTask 让 8 维评分与置信度参与路由评分，但不修改策略权重结构：
// 复杂任务（score>50）提高质量权重、压低成本/延迟权重；简单任务相反；
// Reliability 保持不变。置信度作为可信度折扣——置信度越低，调整越接近 0，
// 即回退到策略默认权重（docs/06-router/02 §11.3 的保守路由口径）。
//
// 返回的权重和恒为 1，每项非负；不改变调用方传入的结构。
func AdjustWeightsForTask(w rtypes.StrategyWeights, score, confidence float64) rtypes.StrategyWeights {
	bias := ((clamp0100(score) - 50) / 50) * clamp01(confidence)
	if math.Abs(bias) < 1e-9 {
		return w // 无置信度或中性分数：原样返回，保证旧策略行为完全不变
	}
	w.Quality += taskWeightShift * bias
	w.Cost -= (taskWeightShift * 2 / 3) * bias
	w.Latency -= (taskWeightShift * 1 / 3) * bias
	w.Quality = math.Max(0, w.Quality)
	w.Cost = math.Max(0, w.Cost)
	w.Latency = math.Max(0, w.Latency)
	w.Reliability = math.Max(0, w.Reliability)
	sum := w.Quality + w.Cost + w.Latency + w.Reliability
	if sum <= 0 {
		return rtypes.DefaultWeights()
	}
	w.Quality /= sum
	w.Cost /= sum
	w.Latency /= sum
	w.Reliability /= sum
	return w
}

// invertedScore 在集合内做 min-max 反向归一化：value 最小者得 100，最大者得 0。
// 有效样本 < 2 或全同值 → 100。
func invertedScore(value float64, all []CandidateMetrics, extract func(CandidateMetrics) (float64, bool)) float64 {
	minV, maxV := 0.0, 0.0
	count := 0
	for _, c := range all {
		v, ok := extract(c)
		if !ok {
			continue
		}
		if count == 0 || v < minV {
			minV = v
		}
		if count == 0 || v > maxV {
			maxV = v
		}
		count++
	}
	if count < 2 || maxV == minV {
		return 100
	}
	return clamp0100((maxV - value) / (maxV - minV) * 100)
}

// OrderResult 是排序后的候选（含评分）。
type OrderResult struct {
	Metric CandidateMetrics
	Score  rtypes.ScoreBreakdown
}

// Rank 按总分降序排序；同分依次比 quality 高 → 成本低 → 延迟低 → ModelID 字典序（保证确定性）。
func Rank(metrics []CandidateMetrics, w rtypes.StrategyWeights) []OrderResult {
	out := make([]OrderResult, 0, len(metrics))
	for _, m := range metrics {
		out = append(out, OrderResult{Metric: m, Score: Score(m, metrics, w)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Score.Total != b.Score.Total {
			return a.Score.Total > b.Score.Total
		}
		if a.Score.Quality != b.Score.Quality {
			return a.Score.Quality > b.Score.Quality
		}
		if a.Metric.Cost != b.Metric.Cost {
			return a.Metric.Cost < b.Metric.Cost
		}
		if a.Metric.LatencyMs != b.Metric.LatencyMs {
			return a.Metric.LatencyMs < b.Metric.LatencyMs
		}
		return a.Metric.ModelID < b.Metric.ModelID
	})
	return out
}
