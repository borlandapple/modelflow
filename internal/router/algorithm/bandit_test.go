package algorithm

import (
	"math/rand"
	"testing"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

func banditRanked() []OrderResult {
	return []OrderResult{
		{
			Metric: CandidateMetrics{ModelID: "m1", Cost: 0.01, LatencyMs: 100},
			Score:  rtypes.ScoreBreakdown{Quality: 70, Cost: 50, Latency: 50, Total: 60},
		},
		{
			Metric: CandidateMetrics{ModelID: "m2", Cost: 0.02, LatencyMs: 200},
			Score:  rtypes.ScoreBreakdown{Quality: 60, Cost: 40, Latency: 40, Total: 58},
		},
	}
}

func TestJointRewardNormalizedAndBounded(t *testing.T) {
	w := NormalizeRewardWeights(RewardWeights{Quality: 2, Cost: 1, Latency: 1})
	if w.Quality+w.Cost+w.Latency < 0.999 || w.Quality+w.Cost+w.Latency > 1.001 {
		t.Fatalf("weights not normalized: %+v", w)
	}
	got := JointReward(rtypes.ScoreBreakdown{Quality: 80, Cost: 100, Latency: 0}, w)
	if got < 0 || got > 1 {
		t.Fatalf("joint reward out of range: %v", got)
	}
	if got := JointReward(rtypes.ScoreBreakdown{}, RewardWeights{}); got < 0 || got > 1 {
		t.Fatalf("zero reward weights should fall back to defaults, got %v", got)
	}
}

func TestUCBScoreColdStartExploresMore(t *testing.T) {
	cold := UCBScore(BanditState{Samples: 0, Mean: 0}, 100, 1)
	mature := UCBScore(BanditState{Samples: 100, Mean: 0.5}, 100, 1)
	if cold <= mature {
		t.Fatalf("cold start should explore more: cold=%v mature=%v", cold, mature)
	}
	if UCBScore(BanditState{Samples: 5, Mean: 0.4}, 100, 1) <= UCBScore(BanditState{Samples: 50, Mean: 0.4}, 100, 1) {
		t.Fatal("more samples should shrink the exploration term")
	}
}

func TestReorderByBanditDisabledKeepsOrder(t *testing.T) {
	cfg := BanditConfig{Enabled: false, ExploreRatio: 1, MinSamples: 1, UCBScale: 1}
	out, explored, mode, bonus := ReorderByBandit(banditRanked(), nil, cfg, 0, rand.New(rand.NewSource(1)))
	if explored || mode != "exploit" || bonus != 0 {
		t.Fatalf("disabled bandit still explored: explored=%v mode=%s bonus=%v", explored, mode, bonus)
	}
	if out[0].Metric.ModelID != "m1" {
		t.Fatalf("order changed when disabled: %s", out[0].Metric.ModelID)
	}
}

func TestReorderByBanditColdStartGetsTrialTraffic(t *testing.T) {
	cfg := BanditConfig{Enabled: true, ExploreRatio: 1, MinSamples: 5, UCBScale: 1}
	states := map[string]BanditState{
		"m1": {Samples: 100, Mean: 0}, // 表现差的老模型
		"m2": {Samples: 0, Mean: 0.5}, // 无样本的新模型
	}
	out, explored, mode, bonus := ReorderByBandit(banditRanked(), states, cfg, 100, rand.New(rand.NewSource(1)))
	if !explored || mode != "explore" {
		t.Fatal("expected exploration")
	}
	if out[0].Metric.ModelID != "m2" {
		t.Fatalf("cold-start model did not get trial traffic: top=%s", out[0].Metric.ModelID)
	}
	if bonus > cfg.ExploreRatio*100+1e-9 {
		t.Fatalf("bonus exceeded cost guard: %v", bonus)
	}
}

func TestReorderByBanditLockedModelUntouched(t *testing.T) {
	cfg := BanditConfig{
		Enabled: true, ExploreRatio: 1, MinSamples: 5, UCBScale: 1,
		LockedModels: map[string]bool{"m1": true},
	}
	states := map[string]BanditState{
		"m1": {Samples: 100, Mean: 0},
		"m2": {Samples: 0, Mean: 0.5},
	}
	out, _, _, _ := ReorderByBandit(banditRanked(), states, cfg, 100, rand.New(rand.NewSource(1)))
	if out[0].Metric.ModelID != "m1" {
		t.Fatalf("locked model was perturbed: top=%s", out[0].Metric.ModelID)
	}
}

func TestReorderByBanditBonusCappedByExploreRatio(t *testing.T) {
	cfg := BanditConfig{Enabled: true, ExploreRatio: 0.1, MinSamples: 1, UCBScale: 10}
	states := map[string]BanditState{
		"m1": {Samples: 1000, Mean: 1},
		"m2": {Samples: 1000, Mean: 1},
	}
	out, _, _, bonus := ReorderByBandit(banditRanked(), states, cfg, 1000, rand.New(rand.NewSource(1)))
	if bonus > 10+1e-9 {
		t.Fatalf("bonus %v exceeds min(explore_ratio*100,25)=10", bonus)
	}
	// 同分同奖励时仍按原稳定顺序，不产生随机抖动。
	if out[0].Metric.ModelID != "m1" {
		t.Fatalf("unexpected tie-break: %s", out[0].Metric.ModelID)
	}
}

func TestReorderByBanditRespectsExploreRatio(t *testing.T) {
	cfg := BanditConfig{Enabled: true, ExploreRatio: 0.5, MinSamples: 1, UCBScale: 1}
	states := map[string]BanditState{
		"m1": {Samples: 100, Mean: 0}, "m2": {Samples: 100, Mean: 0},
	}
	explores := 0
	for seed := int64(1); seed <= 200; seed++ {
		_, explored, _, _ := ReorderByBandit(banditRanked(), states, cfg, 200, rand.New(rand.NewSource(seed)))
		if explored {
			explores++
		}
	}
	if explores < 60 || explores > 140 {
		t.Fatalf("exploration count %d/200 far from 50%%", explores)
	}
}
