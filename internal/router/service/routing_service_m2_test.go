package service

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/router/repository"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

func learningSvc(d *fakeDecisions, stats map[string]repository.ModelStats) *RoutingService {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "model-one", 8000, "chat"),
		candidate("m2", "p2", "model-two", 8000, "chat"),
	}}
	s := &fakeStrategies{s: &rtypes.Strategy{
		Enabled: true, Weights: rtypes.DefaultWeights(), MaxCandidates: 3,
		QualityScores: map[string]float64{"m1": 50, "m2": 49},
	}}
	svc := newSvc(m, s, d, &fakeStats{m: stats}, nil, nil, nil)
	return svc
}

// M2：开关关闭时不产生任何学习痕迹，行为与改造前完全一致。
func TestLearningDisabledKeepsDeterministicDecision(t *testing.T) {
	d := &fakeDecisions{}
	svc := learningSvc(d, map[string]repository.ModelStats{})
	svc.SetLearning(LearningConfig{Enabled: false})

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("Decide failed: %v", err)
	}
	if len(d.logs) != 1 {
		t.Fatalf("decision logs = %d, want 1", len(d.logs))
	}
	if d.logs[0].BanditMode != "" || d.logs[0].BanditScore != 0 {
		t.Fatalf("disabled learning left trace: mode=%q score=%v", d.logs[0].BanditMode, d.logs[0].BanditScore)
	}
	if len(plan.Candidates) == 0 {
		t.Fatal("no candidates")
	}
}

// M2：打开后决策记录必须标记探索模式，且可解释（加分有界）。
func TestLearningEnabledMarksExploration(t *testing.T) {
	d := &fakeDecisions{}
	svc := learningSvc(d, map[string]repository.ModelStats{
		"m1": {ReliabilitySamples: 100, SuccessRate: 0},
	})
	svc.SetLearning(LearningConfig{
		Enabled: true, ExploreRatio: 1, MinSamples: 5, UCBScale: 1,
		RewardQuality: 0.5, RewardCost: 0.25, RewardLatency: 0.25,
	})
	if _, err := svc.Decide(context.Background(), input()); err != nil {
		t.Fatalf("Decide failed: %v", err)
	}
	log := d.logs[0]
	if log.BanditMode != "explore" {
		t.Fatalf("bandit mode = %q, want explore", log.BanditMode)
	}
	if log.BanditScore <= 0 || log.BanditScore > 25 {
		t.Fatalf("bandit bonus out of [0,25]: %v", log.BanditScore)
	}
}

// M2：人工锁定的模型不被探索扰动；关闭学习后排序与锁定探索时一致。
func TestLearningLockedModelKeepsTop(t *testing.T) {
	stats := map[string]repository.ModelStats{
		"m1": {ReliabilitySamples: 100, SuccessRate: 0},
	}

	baselineDecisions := &fakeDecisions{}
	baseline := learningSvc(baselineDecisions, stats)
	baseline.SetLearning(LearningConfig{Enabled: false})
	basePlan, err := baseline.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("baseline Decide failed: %v", err)
	}
	originalTop := basePlan.Candidates[0].ModelID

	lockedDecisions := &fakeDecisions{}
	locked := learningSvc(lockedDecisions, stats)
	locked.SetLearning(LearningConfig{
		Enabled: true, ExploreRatio: 1, MinSamples: 5, UCBScale: 1,
		LockedModels: []string{originalTop},
	})
	plan, err := locked.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("locked Decide failed: %v", err)
	}
	if plan.Candidates[0].ModelID != originalTop {
		t.Fatalf("locked top changed: %s -> %s", originalTop, plan.Candidates[0].ModelID)
	}
}
