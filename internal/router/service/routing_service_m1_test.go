package service

import (
	"context"
	"strings"
	"testing"

	iface "github.com/modelflow/modelflow/internal/router/interface"
	"github.com/modelflow/modelflow/internal/router/repository"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// M1：复杂度信号与置信度必须结构化落到 DecisionLog，而不只是拼进 decision_reason 文本。
func TestDecideLogsStructuredComplexityFields(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "gpt-x", 8000, "chat"),
	}}
	s := &fakeStrategies{s: &rtypes.Strategy{
		Enabled: true, Weights: rtypes.DefaultWeights(), MaxCandidates: 3,
	}}
	d := &fakeDecisions{}
	st := &fakeStats{m: map[string]repository.ModelStats{}}
	svc := newSvc(m, s, d, st, nil, nil, nil)

	if _, err := svc.Decide(context.Background(), input()); err != nil {
		t.Fatalf("Decide failed: %v", err)
	}
	if len(d.logs) != 1 {
		t.Fatalf("decision logs = %d, want 1", len(d.logs))
	}
	log := d.logs[0]
	if log.Signals == nil {
		t.Fatal("structured signals not recorded")
	}
	if log.ConfidenceLevel == "" {
		t.Fatal("confidence level not recorded")
	}
	if log.TaskScore <= 0 || log.TaskConfidence <= 0 {
		t.Fatalf("task score/confidence not recorded: score=%v conf=%v", log.TaskScore, log.TaskConfidence)
	}
	if !strings.Contains(log.DecisionReason, "task_score=") {
		t.Fatalf("decision_reason lost human-readable score: %q", log.DecisionReason)
	}
	t.Logf("recorded: complexity=%s score=%.1f conf=%.2f/%s signals=%+v",
		log.Complexity, log.TaskScore, log.TaskConfidence, log.ConfidenceLevel, *log.Signals)
}

// M1：复杂信号（代码 + 工具 + 长文本）必须体现在结构化 signal_count 与布尔明细中，
// 否则「trivial→simple 误抬」这类问题仍无法在指标侧按信号分桶定位。
func TestDecideRecordsCodeAndToolSignals(t *testing.T) {
	long := strings.Repeat("write a function to sort a list ", 40)
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "gpt-x", 32000, "chat", "code", "tools"),
	}}
	s := &fakeStrategies{s: &rtypes.Strategy{
		Enabled: true, Weights: rtypes.DefaultWeights(), MaxCandidates: 3,
	}}
	d := &fakeDecisions{}
	st := &fakeStats{m: map[string]repository.ModelStats{}}
	svc := newSvc(m, s, d, st, nil, nil, nil)

	in := input()
	in.Messages = []iface.Message{{Role: "user", Content: long}}
	in.Tools = 2
	if _, err := svc.Decide(context.Background(), in); err != nil {
		t.Fatalf("Decide failed: %v", err)
	}
	if len(d.logs) != 1 || d.logs[0].Signals == nil {
		t.Fatal("no structured decision log")
	}
	if !d.logs[0].Signals.NeedsCode || !d.logs[0].Signals.NeedsTools {
		t.Fatalf("code/tool signals missing: %+v", *d.logs[0].Signals)
	}
}
