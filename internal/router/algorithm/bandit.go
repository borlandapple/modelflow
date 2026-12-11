package algorithm

import (
	"math"
	"math/rand"
	"sort"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// RewardWeights 是联合奖励的权重（质量 / 成本 / 延迟），用于在线学习。
// 与 StrategyWeights 的区别：这里不含 reliability（它作为状态修正单独进入均值）。
type RewardWeights struct {
	Quality float64
	Cost    float64
	Latency float64
}

// DefaultRewardWeights 给出保守的默认奖励权重。
func DefaultRewardWeights() RewardWeights {
	return RewardWeights{Quality: 0.5, Cost: 0.25, Latency: 0.25}
}

// NormalizeRewardWeights 归一化权重：负数归零、全零回退默认值、和强制为 1。
func NormalizeRewardWeights(w RewardWeights) RewardWeights {
	if w.Quality < 0 {
		w.Quality = 0
	}
	if w.Cost < 0 {
		w.Cost = 0
	}
	if w.Latency < 0 {
		w.Latency = 0
	}
	sum := w.Quality + w.Cost + w.Latency
	if sum <= 0 {
		return DefaultRewardWeights()
	}
	return RewardWeights{Quality: w.Quality / sum, Cost: w.Cost / sum, Latency: w.Latency / sum}
}

// BanditConfig 控制在线学习的探索强度与边界。
type BanditConfig struct {
	Enabled      bool
	ExploreRatio float64 // 每次决策进入探索的概率，0-1
	MinSamples   int     // 样本量门槛：低于此值视为冷启动，给满额探索加分
	UCBScale     float64 // UCB 探索系数，越大越倾向试探
	Reward       RewardWeights
	LockedModels map[string]bool // 人工锁定：这些模型不参与扰动
}

// BanditState 是单模型的在线学习统计量。
// 数据从已有的质量画像、调用统计与评分重建，不依赖进程内累积，跨进程一致。
type BanditState struct {
	Samples int     // 调用样本数
	Mean    float64 // 联合奖励均值，0-1
}

// JointReward 把四维评分折算为 0-1 的联合奖励（只用质量 / 成本 / 延迟）。
func JointReward(sb rtypes.ScoreBreakdown, w RewardWeights) float64 {
	nw := NormalizeRewardWeights(w)
	v := nw.Quality*clamp0100(sb.Quality)/100 +
		nw.Cost*clamp0100(sb.Cost)/100 +
		nw.Latency*clamp0100(sb.Latency)/100
	return clamp01(v)
}

// UCBScore 返回 UCB 上界：均值 + 探索项。样本为 0 时给最大探索项，
// 保证新模型能被试探；总样本不足时退化为纯均值。
func UCBScore(state BanditState, totalSamples int, scale float64) float64 {
	if state.Samples <= 0 {
		return math.Max(0, scale) * 2
	}
	mean := clamp01(state.Mean)
	if totalSamples <= 1 {
		return mean
	}
	bonus := math.Max(0, scale) * math.Sqrt(2*math.Log(float64(totalSamples))/float64(state.Samples))
	return mean + bonus
}

// ReorderByBandit 在原评分排序基础上按 UCB 加分重排。
// 只有本次决策命中 exploreRatio 才扰动，否则保持确定性排序（利用路径不变）。
// 返回 (重排结果, 是否探索, 模式标记, 头部候选的探索加分)。
//
// 关键约束：
//   - 人工锁定模型不加分、不被扰动；
//   - 冷启动（样本不足）给满额探索加分，让新模型获得可观测的试探流量；
//   - 任何加分都不超过 min(exploreRatio*100, 25)，避免探索把成本/延迟失控地抬高。
func ReorderByBandit(ranked []OrderResult, states map[string]BanditState,
	cfg BanditConfig, totalSamples int, rng *rand.Rand,
) ([]OrderResult, bool, string, float64) {
	if !cfg.Enabled || len(ranked) < 2 || rng == nil {
		return ranked, false, "exploit", 0
	}
	ratio := math.Max(0, math.Min(1, cfg.ExploreRatio))
	if ratio <= 0 {
		return ranked, false, "exploit", 0
	}
	out := make([]OrderResult, len(ranked))
	copy(out, ranked)

	// 人工锁定优先：锁定模型在候选中即直通，完全跳过探索（关键业务可回滚）。
	for i := range out {
		if cfg.LockedModels[out[i].Metric.ModelID] {
			if i > 0 {
				locked := out[i]
				copy(out[1:i+1], out[0:i])
				out[0] = locked
			}
			return out, true, "locked", 0
		}
	}
	if rng.Float64() >= ratio {
		return ranked, false, "exploit", 0
	}

	// 加分上限同时受探索比例与绝对分值约束，避免 ratio=1 时把成本/延迟完全让位。
	maxBonus := math.Min(ratio*100, 25)
	bonusOf := make(map[string]float64, len(ranked))
	for i := range out {
		id := out[i].Metric.ModelID
		bonus := maxBonus
		if state, ok := states[id]; ok && state.Samples >= cfg.MinSamples {
			bonus = math.Min(UCBScore(state, totalSamples, cfg.UCBScale)*maxBonus, maxBonus)
		}
		bonusOf[id] = bonus
		out[i].Score.Total += bonus
		out[i].Score.Quality += bonus // 并列时由探索加分优先打破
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
	return out, true, "explore", bonusOf[out[0].Metric.ModelID]
}
