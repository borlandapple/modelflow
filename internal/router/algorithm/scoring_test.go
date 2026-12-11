package algorithm

import (
	"math"
	"testing"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestScoreNormalization(t *testing.T) {
	all := []CandidateMetrics{
		{ModelID: "cheap", Quality: 60, Cost: 0.1, CostKnown: true, LatencyMs: 1000, Reliability: 1.0},
		{ModelID: "exp", Quality: 60, Cost: 0.2, CostKnown: true, LatencyMs: 1000, Reliability: 1.0},
	}
	w := rtypes.DefaultWeights()

	cheap := Score(all[0], all, w)
	exp := Score(all[1], all, w)

	if !approx(cheap.Cost, 100) {
		t.Errorf("cheapest cost score = %v, want 100", cheap.Cost)
	}
	if !approx(exp.Cost, 0) {
		t.Errorf("most expensive cost score = %v, want 0", exp.Cost)
	}
	// total: 0.4*60 + 0.3*100 + 0.2*100 + 0.1*100 = 84
	if !approx(cheap.Total, 84) {
		t.Errorf("cheap total = %v, want 84", cheap.Total)
	}
	if !approx(exp.Total, 54) {
		t.Errorf("exp total = %v, want 54", exp.Total)
	}
	// 三者全同成本 → 都是 100
	same := []CandidateMetrics{
		{ModelID: "a", Cost: 0.15, CostKnown: true},
		{ModelID: "b", Cost: 0.15, CostKnown: true},
	}
	if !approx(Score(same[0], same, w).Cost, 100) {
		t.Error("identical costs should all score 100")
	}
	// 单候选 → 各归一化维满分
	one := []CandidateMetrics{{ModelID: "solo", Cost: 3, CostKnown: true, LatencyMs: 9000}}
	sb := Score(one[0], one, w)
	if !approx(sb.Cost, 100) || !approx(sb.Latency, 100) {
		t.Errorf("single candidate: cost=%v latency=%v, want 100/100", sb.Cost, sb.Latency)
	}
	// 无价格信息 → 成本维 100
	unk := Score(CandidateMetrics{ModelID: "x"}, all, w)
	if !approx(unk.Cost, 100) {
		t.Errorf("unknown price cost score = %v, want 100", unk.Cost)
	}
	// reliability 0-1 → 0-100
	if !approx(Score(CandidateMetrics{Reliability: 0.5}, all, w).Reliability, 50) {
		t.Error("reliability 0.5 should map to 50")
	}
}

func TestRankOrderingAndTieBreaks(t *testing.T) {
	w := rtypes.DefaultWeights()

	// 总分不同
	metrics := []CandidateMetrics{
		{ModelID: "b", Quality: 60, Cost: 0.2, CostKnown: true, Reliability: 1},
		{ModelID: "a", Quality: 60, Cost: 0.1, CostKnown: true, Reliability: 1},
	}
	ranked := Rank(metrics, w)
	if ranked[0].Metric.ModelID != "a" {
		t.Fatalf("cheaper model should rank first, got %s", ranked[0].Metric.ModelID)
	}

	// 总分相同 → quality 高者先
	metrics = []CandidateMetrics{
		{ModelID: "loq", Quality: 50, Cost: 0.1, CostKnown: true, LatencyMs: 500, Reliability: 1},
		{ModelID: "hiq", Quality: 90, Cost: 0.2, CostKnown: true, LatencyMs: 500, Reliability: 1},
	}
	ranked = Rank(metrics, w)
	if ranked[0].Score.Total < ranked[1].Score.Total {
		t.Fatal("rank order inconsistent with totals")
	}

	// 完全同分 → 成本低者先，再 ModelID
	metrics = []CandidateMetrics{
		{ModelID: "z", Quality: 60, Cost: 0.3, CostKnown: true, LatencyMs: 100, Reliability: 0.5},
		{ModelID: "m", Quality: 60, Cost: 0.1, CostKnown: true, LatencyMs: 100, Reliability: 0.5},
		{ModelID: "a", Quality: 60, Cost: 0.3, CostKnown: true, LatencyMs: 100, Reliability: 0.5},
	}
	ranked = Rank(metrics, w)
	if ranked[0].Metric.ModelID != "m" {
		t.Fatalf("tie should break by lowest cost, got %s", ranked[0].Metric.ModelID)
	}
	if ranked[1].Metric.ModelID != "a" || ranked[2].Metric.ModelID != "z" {
		t.Fatalf("equal-cost tie should break by ModelID asc, got %s,%s", ranked[1].Metric.ModelID, ranked[2].Metric.ModelID)
	}
}

func TestAdjustWeightsForComplexityTrivial(t *testing.T) {
	base := rtypes.DefaultWeights()

	// trivial 即使置信度极低也强制成本/延迟优先，不受置信度折扣影响
	got := AdjustWeightsForComplexity(base, rtypes.ComplexityTrivial, 14.2, 0.14)
	if got.Quality >= base.Quality || got.Cost <= base.Cost || got.Latency <= base.Latency {
		t.Errorf("trivial should favor cost/latency regardless of confidence: base=%+v got=%+v", base, got)
	}
	if sum := got.Quality + got.Cost + got.Latency + got.Reliability; !approx(sum, 1) {
		t.Errorf("trivial weights sum = %v, want 1", sum)
	}
	// 同样输入下 trivial 的偏置必须强于走 score×confidence 折扣的普通路径
	discounted := AdjustWeightsForTask(base, 14.2, 0.14)
	if got.Cost <= discounted.Cost {
		t.Errorf("trivial cost weight %v should exceed discounted %v", got.Cost, discounted.Cost)
	}

	// 非 trivial 等级委托原逻辑，行为不变
	for _, level := range []rtypes.Complexity{rtypes.ComplexitySimple, rtypes.ComplexityMedium, rtypes.ComplexityComplex} {
		if viaComplexity := AdjustWeightsForComplexity(base, level, 90, 0.8); viaComplexity != AdjustWeightsForTask(base, 90, 0.8) {
			t.Errorf("level %s should delegate to AdjustWeightsForTask", level)
		}
	}
}

func TestAdjustWeightsForTask(t *testing.T) {
	base := rtypes.DefaultWeights()

	// 零置信度 / 中性分数：保守回退，权重完全不变
	if got := AdjustWeightsForTask(base, 90, 0); got != base {
		t.Errorf("zero confidence should keep weights, got %+v", got)
	}
	if got := AdjustWeightsForTask(base, 50, 1); got != base {
		t.Errorf("neutral score should keep weights, got %+v", got)
	}

	// 高复杂度 + 高置信：质量权重上升，成本/延迟下降，和仍为 1
	complexW := AdjustWeightsForTask(base, 90, 0.8)
	if complexW.Quality <= base.Quality || complexW.Cost >= base.Cost || complexW.Latency >= base.Latency {
		t.Errorf("complex task should favor quality: base=%+v got=%+v", base, complexW)
	}
	if sum := complexW.Quality + complexW.Cost + complexW.Latency + complexW.Reliability; !approx(sum, 1) {
		t.Errorf("complex weights sum = %v, want 1", sum)
	}

	// 低复杂度：成本优先，质量权重下降
	simpleW := AdjustWeightsForTask(base, 10, 0.8)
	if simpleW.Quality >= base.Quality || simpleW.Cost <= base.Cost || simpleW.Latency <= base.Latency {
		t.Errorf("simple task should favor cost/latency: base=%+v got=%+v", base, simpleW)
	}

	// 置信度折扣：低置信的调整幅度应小于高置信
	lowConf := AdjustWeightsForTask(base, 90, 0.2)
	if lowConf.Quality >= complexW.Quality {
		t.Errorf("lower confidence should shrink adjustment: low=%+v high=%+v", lowConf, complexW)
	}

	// 极端自定义权重被钳制后仍归一且非负
	extreme := rtypes.StrategyWeights{Quality: 0.01, Cost: 0.01, Latency: 0.01, Reliability: 0.97}
	got := AdjustWeightsForTask(extreme, 10, 1)
	if got.Quality < 0 || got.Cost < 0 || got.Latency < 0 || got.Reliability < 0 {
		t.Errorf("negative weight after adjustment: %+v", got)
	}
	if sum := got.Quality + got.Cost + got.Latency + got.Reliability; !approx(sum, 1) {
		t.Errorf("extreme weights sum = %v, want 1", sum)
	}
}
