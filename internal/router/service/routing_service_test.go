package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	budgetiface "github.com/modelflow/modelflow/internal/budget/interface"
	budgettypes "github.com/modelflow/modelflow/internal/budget/types"
	costiface "github.com/modelflow/modelflow/internal/cost/interface"
	costtypes "github.com/modelflow/modelflow/internal/cost/types"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	iface "github.com/modelflow/modelflow/internal/router/interface"
	"github.com/modelflow/modelflow/internal/router/repository"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// --- fakes ---

type fakeModels struct{ cands []rtypes.ModelCandidate }

func (f *fakeModels) ListAll(context.Context, string) ([]rtypes.ModelCandidate, error) {
	return f.cands, nil
}

type fakeStrategies struct {
	s     *rtypes.Strategy
	err   error
	calls int
}

func (f *fakeStrategies) GetActive(context.Context) (*rtypes.Strategy, error) {
	f.calls++
	return f.s, f.err
}

type fakeDecisions struct {
	logs []*rtypes.DecisionLog
	err  error
}

func (f *fakeDecisions) Insert(_ context.Context, d *rtypes.DecisionLog) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if d.RequestRecordID == "" { // 与真实 DecisionRepo 一致：NOT NULL 列缺失时跳过
		return "", nil
	}
	f.logs = append(f.logs, d)
	return fmt.Sprintf("decision-%d", len(f.logs)), nil
}

type fakeStats struct {
	m map[string]repository.ModelStats
}

func (f *fakeStats) GetModelStats(context.Context) (map[string]repository.ModelStats, error) {
	return f.m, nil
}

type fakeCircuit struct {
	snaps []providertypes.ProviderStatusSnapshot
}

func (f *fakeCircuit) Snapshot() []providertypes.ProviderStatusSnapshot { return f.snaps }

type fakeMeter struct{ costs map[string]float64 }

func (f *fakeMeter) Predict(_ context.Context, modelID string, _, _ int) (*costtypes.Prediction, error) {
	c, ok := f.costs[modelID]
	if !ok {
		return nil, errors.New("no price")
	}
	return &costtypes.Prediction{ModelID: modelID, TotalCost: c}, nil
}
func (f *fakeMeter) Record(context.Context, *costtypes.UsageInput) (*costtypes.UsageRecord, error) {
	panic("unused")
}
func (f *fakeMeter) Query(context.Context, costtypes.UsageFilter) ([]*costtypes.UsageRecord, error) {
	panic("unused")
}
func (f *fakeMeter) Summarize(context.Context, costtypes.UsageFilter) (*costtypes.UsageSummary, error) {
	panic("unused")
}

type fakeBudget struct{ exceeded bool }

func (f *fakeBudget) Check(context.Context, string, float64) error {
	if f.exceeded {
		return apperrors.New(apperrors.ErrBudgetExceeded, "budget exceeded", nil)
	}
	return nil
}
func (f *fakeBudget) Reserve(context.Context, string, string, float64) (*budgettypes.Reservation, error) {
	panic("unused")
}
func (f *fakeBudget) Settle(context.Context, string, float64) error { panic("unused") }
func (f *fakeBudget) Release(context.Context, string) error         { panic("unused") }

// --- helpers ---

func candidate(id, provider, model string, window int, caps ...string) rtypes.ModelCandidate {
	return rtypes.ModelCandidate{
		ModelID: id, ProviderID: provider, ExternalModel: model, DisplayName: model,
		ContextWindow: window, Capabilities: caps, HealthStatus: "healthy",
	}
}

func newSvc(m *fakeModels, s *fakeStrategies, d *fakeDecisions, st *fakeStats,
	c *fakeCircuit, meter *fakeMeter, budget *fakeBudget,
) *RoutingService {
	// typed-nil 指针装进接口会得到非 nil 接口，需显式判空
	var circ CircuitSnapshot
	if c != nil {
		circ = c
	}
	var mtr costiface.CostMeter
	if meter != nil {
		mtr = meter
	}
	var bud budgetiface.BudgetManager
	if budget != nil {
		bud = budget
	}
	return NewRoutingService(m, s, d, st, circ, mtr, bud)
}

func input() iface.RoutingInput {
	return iface.RoutingInput{
		RequestRecordID: "req-record-1",
		RequestID:       "req-1",
		Messages:        []iface.Message{{Role: "user", Content: "hello there"}},
	}
}

// --- tests ---

func TestDecideHappyPath(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "gpt-x", 8000),
		candidate("m2", "p1", "gpt-cheap", 8000),
		candidate("m3", "p2", "gpt-mid", 8000),
	}}
	s := &fakeStrategies{s: rtypes.DefaultStrategy()}
	d := &fakeDecisions{}
	meter := &fakeMeter{costs: map[string]float64{"m1": 0.30, "m2": 0.10, "m3": 0.20}}
	svc := newSvc(m, s, d, &fakeStats{}, nil, meter, nil)

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(plan.Candidates) != 3 {
		t.Fatalf("want 3 candidates, got %d", len(plan.Candidates))
	}
	if plan.Candidates[0].ModelID != "m2" {
		t.Errorf("cheapest should rank first, got %s", plan.Candidates[0].ModelID)
	}
	if plan.Complexity != string(rtypes.ComplexityTrivial) {
		t.Errorf("complexity = %s, want trivial", plan.Complexity)
	}
	if plan.DecisionID == "" {
		t.Error("decision should be logged")
	}
	if len(d.logs) != 1 || d.logs[0].SelectedModelID != "m2" {
		t.Fatalf("bad decision log: %+v", d.logs)
	}
	if d.logs[0].FinalScore <= 0 {
		t.Error("final score should be positive")
	}
	// 候选按排名排序，评分明细齐全
	top := d.logs[0].Candidates[0]
	if top.Scores == nil || top.Scores.Total <= 0 {
		t.Errorf("top candidate missing scores: %+v", top)
	}
}

func TestDecideAllFilteredOut(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "chat-a", 8000, "streaming"),
	}}
	s := &fakeStrategies{s: rtypes.DefaultStrategy()}
	svc := newSvc(m, s, &fakeDecisions{}, &fakeStats{}, nil, nil, nil)

	in := input()
	in.Messages[0].Content = "write a function returning json" // code+json 信号
	_, err := svc.Decide(context.Background(), in)
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrNoCandidateModel {
		t.Fatalf("want NO_CANDIDATE_MODEL, got %v", err)
	}
}

func TestDecideStrategyDisabled(t *testing.T) {
	strategy := rtypes.DefaultStrategy()
	strategy.Enabled = false
	svc := newSvc(&fakeModels{cands: []rtypes.ModelCandidate{candidate("m1", "p1", "a", 8000)}},
		&fakeStrategies{s: strategy}, &fakeDecisions{}, &fakeStats{}, nil, nil, nil)

	_, err := svc.Decide(context.Background(), input())
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrRoutingDisabled {
		t.Fatalf("want ROUTING_DISABLED, got %v", err)
	}
}

func TestDecideContextWindowFilter(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("small", "p1", "small-ctx", 1000),
		candidate("big", "p2", "big-ctx", 32000),
	}}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{},
		&fakeStats{}, nil, nil, nil)

	in := input()
	// medium 复杂度预期输出 500；构造 900 token 输入 → small(1000) 不满足
	in.Messages[0].Content = fmt.Sprintf("summarize: %s", longText(1100))
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].ModelID != "big" {
		t.Fatalf("small model should be filtered, got %+v", plan.Candidates)
	}
}

func TestDecideCircuitOpenExcluded(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "a", 8000),
		candidate("m2", "p2", "b", 8000),
	}}
	circ := &fakeCircuit{snaps: []providertypes.ProviderStatusSnapshot{
		{ProviderID: "p1", Circuit: providertypes.CircuitOpen},
		{ProviderID: "p2", Circuit: providertypes.CircuitClosed},
	}}
	meter := &fakeMeter{costs: map[string]float64{"m1": 0.01, "m2": 0.5}} // m1 更便宜但被熔断排除
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{},
		&fakeStats{}, circ, meter, nil)

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "m2" {
		t.Errorf("circuit-open provider should be excluded, got %s", plan.Candidates[0].ModelID)
	}
}

func TestDecideBudgetFilter(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "a", 8000),
	}}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{},
		&fakeStats{}, nil, &fakeMeter{costs: map[string]float64{"m1": 0.05}}, &fakeBudget{exceeded: true})

	_, err := svc.Decide(context.Background(), input())
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrNoCandidateModel {
		t.Fatalf("budget-exceeded candidate should be filtered, got %v", err)
	}
}

func TestDecideUsesHistoryStats(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "slow-flaky", 8000),
		candidate("m2", "p2", "fast-reliable", 8000),
	}}
	st := &fakeStats{m: map[string]repository.ModelStats{
		"m1": {LatencyEWMAms: 9000, LatencySamples: 30, SuccessRate: 0.5, ReliabilitySamples: 40},
		"m2": {LatencyEWMAms: 500, LatencySamples: 30, SuccessRate: 1.0, ReliabilitySamples: 40},
	}}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{}, st, nil, nil, nil)

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "m2" {
		t.Errorf("fast+reliable should win, got %s", plan.Candidates[0].ModelID)
	}
}

func TestDecideMaxCandidatesCap(t *testing.T) {
	strategy := rtypes.DefaultStrategy()
	strategy.MaxCandidates = 2
	var cands []rtypes.ModelCandidate
	var costs map[string]float64 = map[string]float64{}
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("m%d", i)
		cands = append(cands, candidate(id, "p1", id, 8000))
		costs[id] = float64(i) * 0.1
	}
	m := &fakeModels{cands: cands}
	svc := newSvc(m, &fakeStrategies{s: strategy}, &fakeDecisions{},
		&fakeStats{}, nil, &fakeMeter{costs: costs}, nil)

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(plan.Candidates) != 2 {
		t.Fatalf("want 2 candidates, got %d", len(plan.Candidates))
	}
	if plan.Candidates[0].ModelID != "m0" {
		t.Errorf("cheapest first, got %s", plan.Candidates[0].ModelID)
	}
}

func TestDecidePerformance50ms(t *testing.T) {
	var cands []rtypes.ModelCandidate
	costs := map[string]float64{}
	for i := 0; i < 200; i++ {
		id := fmt.Sprintf("m%03d", i)
		cands = append(cands, candidate(id, fmt.Sprintf("p%d", i%5), id, 8000))
		costs[id] = float64(i%17) * 0.01
	}
	m := &fakeModels{cands: cands}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{},
		&fakeStats{}, nil, &fakeMeter{costs: costs}, &fakeBudget{})

	start := time.Now()
	plan, err := svc.Decide(context.Background(), input())
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(plan.Candidates) != 3 {
		t.Fatalf("want 3, got %d", len(plan.Candidates))
	}
	// 单测环境含策略首次加载，放宽到 50ms（验收针对决策本身）
	if elapsed > 50*time.Millisecond {
		t.Errorf("decision took %v, want < 50ms", elapsed)
	}
}

func TestStrategyCacheTTLAndInvalidate(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{candidate("m1", "p1", "a", 8000)}}
	s := &fakeStrategies{s: rtypes.DefaultStrategy()}
	svc := newSvc(m, s, &fakeDecisions{}, &fakeStats{}, nil, nil, nil)

	for i := 0; i < 3; i++ {
		if _, err := svc.Decide(context.Background(), input()); err != nil {
			t.Fatal(err)
		}
	}
	if s.calls != 1 {
		t.Errorf("strategy should be cached, calls = %d, want 1", s.calls)
	}
	svc.InvalidateStrategyCache()
	if _, err := svc.Decide(context.Background(), input()); err != nil {
		t.Fatal(err)
	}
	if s.calls != 2 {
		t.Errorf("invalidate should force refetch, calls = %d, want 2", s.calls)
	}
}

func TestDecideNilRequestRecordSkipsLog(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{candidate("m1", "p1", "a", 8000)}}
	d := &fakeDecisions{}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, d, &fakeStats{}, nil, nil, nil)

	in := input()
	in.RequestRecordID = ""
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.DecisionID != "" {
		t.Error("no decision id expected when request record missing")
	}
}

func longText(approxTokens int) string {
	// EstimateChat 约 1 token/word；用 "word " 重复
	out := make([]byte, 0, approxTokens*5)
	for i := 0; i < approxTokens; i++ {
		out = append(out, "word "...)
	}
	return string(out)
}

// --- P08 质量历史回灌 ---

func TestDecideQualityHistoryOverridesStaticWhenEnoughSamples(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "a", 8000),
		candidate("m2", "p2", "b", 8000),
	}}
	strategy := rtypes.DefaultStrategy()
	strategy.QualityScores = map[string]float64{"m1": 90} // 静态说好
	svc := newSvc(m, &fakeStrategies{s: strategy}, &fakeDecisions{}, &fakeStats{}, nil, nil, nil)

	calls := 0
	svc.SetQualityReader(func(context.Context) (map[string]QualitySample, error) {
		calls++
		return map[string]QualitySample{
			"m1": {AvgScore: 10, Samples: 10}, // 历史说差 → 覆盖静态
			"m2": {AvgScore: 90, Samples: 10},
		}, nil
	}, 5)

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatal(err)
	}
	if plan.Candidates[0].ModelID != "m2" {
		t.Errorf("history quality should win over static map, top = %s", plan.Candidates[0].ModelID)
	}
	// 缓存：第二次 Decide 不再调用 reader
	if _, err := svc.Decide(context.Background(), input()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("quality history should be cached, calls = %d", calls)
	}
}

func TestDecideQualityHistoryInsufficientSamplesKeepsStatic(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{
		candidate("m1", "p1", "a", 8000),
		candidate("m2", "p2", "b", 8000),
	}}
	strategy := rtypes.DefaultStrategy()
	strategy.QualityScores = map[string]float64{"m1": 90}
	svc := newSvc(m, &fakeStrategies{s: strategy}, &fakeDecisions{}, &fakeStats{}, nil, nil, nil)
	svc.SetQualityReader(func(context.Context) (map[string]QualitySample, error) {
		return map[string]QualitySample{
			"m1": {AvgScore: 10, Samples: 2}, // 样本不足，维持静态 90
			"m2": {AvgScore: 90, Samples: 20},
		}, nil
	}, 5)

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatal(err)
	}
	if plan.Candidates[0].ModelID != "m1" {
		t.Errorf("low-sample history must not override static, top = %s", plan.Candidates[0].ModelID)
	}
}

func TestDecideQualityReaderErrorDegradesGracefully(t *testing.T) {
	m := &fakeModels{cands: []rtypes.ModelCandidate{candidate("m1", "p1", "a", 8000)}}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{}, &fakeStats{}, nil, nil, nil)
	svc.SetQualityReader(func(context.Context) (map[string]QualitySample, error) {
		return nil, errors.New("db down")
	}, 5)

	if _, err := svc.Decide(context.Background(), input()); err != nil {
		t.Fatalf("reader error must not fail decision: %v", err)
	}
}

// --- P1-4 privacy hard constraint ---

type fakePrivacy struct{ allowCloud bool }

func (f *fakePrivacy) AllowCloud(context.Context, string) bool { return f.allowCloud }

func TestDecidePrivacyFiltersCloudWhenSensitive(t *testing.T) {
	cloud := candidate("m-cloud", "p-openai", "gpt-x", 8000)
	cloud.IsCloud = true
	local := candidate("m-local", "p-ollama", "qwen", 8000)
	m := &fakeModels{cands: []rtypes.ModelCandidate{cloud, local}}
	d := &fakeDecisions{}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, d, &fakeStats{}, nil, nil, nil)
	svc.SetPrivacyPolicy(true, &fakePrivacy{allowCloud: false})

	in := input()
	in.Sensitive = true
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].ModelID != "m-local" {
		t.Fatalf("only local model should survive privacy filter: %+v", plan.Candidates)
	}
	if len(d.logs) != 1 {
		t.Fatalf("want 1 decision log, got %d", len(d.logs))
	}
	found := false
	for _, c := range d.logs[0].Candidates {
		if c.ModelID == "m-cloud" && strings.HasPrefix(c.ExcludedReason, "filtered_by=privacy") {
			found = true
		}
	}
	if !found {
		t.Errorf("decision log missing filtered_by=privacy exclusion: %+v", d.logs[0].Candidates)
	}
	if !strings.Contains(d.logs[0].DecisionReason, "filtered_by=privacy") {
		t.Errorf("decision reason missing privacy marker: %s", d.logs[0].DecisionReason)
	}
}

func TestDecidePrivacyDisabledKeepsCloud(t *testing.T) {
	cloud := candidate("m-cloud", "p-openai", "gpt-x", 8000)
	cloud.IsCloud = true
	m := &fakeModels{cands: []rtypes.ModelCandidate{cloud}}
	svc := newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{}, &fakeStats{}, nil, nil, nil)
	svc.SetPrivacyPolicy(false, &fakePrivacy{allowCloud: false})

	in := input()
	in.Sensitive = true
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(plan.Candidates) != 1 {
		t.Fatalf("privacy disabled must keep cloud candidate, got %d", len(plan.Candidates))
	}
}

// complexityCloudInput 构造一个高评分/高置信的多信号任务（代码+JSON+多步骤+精确性）。
func complexityCloudInput() iface.RoutingInput {
	return iface.RoutingInput{
		RequestRecordID: "req-cloud",
		RequestID:       "req-cloud",
		Messages:        []iface.Message{{Role: "user", Content: "任务：\n1. 分析代码并比较实现\n2. 输出 JSON schema\n必须精确，如果失败则重试"}},
	}
}

func newCloudEscalationSvc(withCloud bool) *RoutingService {
	local := candidate("local", "p1", "local-model", 8000)
	local.IsCloud = false
	cands := []rtypes.ModelCandidate{local}
	if withCloud {
		cloud := candidate("cloud", "p2", "cloud-model", 8000)
		cloud.IsCloud = true
		cands = append(cands, cloud)
	}
	m := &fakeModels{cands: cands}
	// 本地更便宜 → 默认排序第一；云更贵 → 默认第二。
	meter := &fakeMeter{costs: map[string]float64{"local": 0.01, "cloud": 0.50}}
	return newSvc(m, &fakeStrategies{s: rtypes.DefaultStrategy()}, &fakeDecisions{},
		&fakeStats{}, nil, meter, nil)
}

func TestDecideComplexityCloudEscalation(t *testing.T) {
	svc := newCloudEscalationSvc(true)
	svc.SetComplexityCloud(true, 30, 0.5) // 低于实测的 47.5 分 / 0.70 置信

	plan, err := svc.Decide(context.Background(), complexityCloudInput())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if len(plan.Candidates) < 2 {
		t.Fatalf("want local + cloud candidates, got %d", len(plan.Candidates))
	}
	if plan.Candidates[0].ModelID != "cloud" {
		t.Errorf("escalation should put cloud first, got %s", plan.Candidates[0].ModelID)
	}
	if plan.Candidates[1].ModelID != "local" {
		t.Errorf("local should become upgrade fallback, got %s", plan.Candidates[1].ModelID)
	}
}

func TestDecideComplexityCloudDisabledKeepsLocal(t *testing.T) {
	svc := newCloudEscalationSvc(true)
	svc.SetComplexityCloud(false, 30, 0.5)

	plan, err := svc.Decide(context.Background(), complexityCloudInput())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "local" {
		t.Errorf("disabled escalation should keep cheapest local first, got %s", plan.Candidates[0].ModelID)
	}
}

func TestDecideComplexityCloudBelowThresholdKeepsLocal(t *testing.T) {
	svc := newCloudEscalationSvc(true)
	svc.SetComplexityCloud(true, 90, 0.99) // 阈值极高，短聊天不触发

	plan, err := svc.Decide(context.Background(), input())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "local" {
		t.Errorf("below-threshold should keep local first, got %s", plan.Candidates[0].ModelID)
	}
}

func TestDecideComplexityCloudNoCloudCandidateFallsBack(t *testing.T) {
	svc := newCloudEscalationSvc(false)
	svc.SetComplexityCloud(true, 30, 0.5)

	plan, err := svc.Decide(context.Background(), complexityCloudInput())
	if err != nil {
		t.Fatalf("no cloud candidate must not fail, got %v", err)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].ModelID != "local" {
		t.Errorf("no cloud candidate should fall back to local, got %+v", plan.Candidates)
	}
}

// 语义类复杂任务（多步骤，但未达 complex 五信号）的置信度天然偏低（实测约 0.54）。
// 生产默认门槛已降到 0.10，这里用生产同款阈值验证它确实能升云——
// 旧门槛 0.65 会把这类任务错误地留在本地模型。
func TestDecideComplexityCloudLowConfidenceSemanticTask(t *testing.T) {
	svc := newCloudEscalationSvc(true)
	svc.SetComplexityCloud(true, 20, 0.10)

	in := iface.RoutingInput{
		RequestRecordID: "req-semantic", RequestID: "req-semantic",
		Messages: []iface.Message{{Role: "user", Content: "任务：\n1. 分析数据\n2. 生成报告"}},
	}
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "cloud" {
		t.Errorf("low-confidence semantic task should escalate, got %s", plan.Candidates[0].ModelID)
	}
}

// 短问答：score 9.25 / confidence 0.096，低于生产阈值，必须保持本地，避免无谓云费用。
func TestDecideComplexityCloudShortChatStaysLocal(t *testing.T) {
	svc := newCloudEscalationSvc(true)
	svc.SetComplexityCloud(true, 20, 0.10)

	in := iface.RoutingInput{
		RequestRecordID: "req-short", RequestID: "req-short",
		Messages: []iface.Message{{Role: "user", Content: "你好，今天天气怎么样？"}},
	}
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "local" {
		t.Errorf("short chat should stay local, got %s", plan.Candidates[0].ModelID)
	}
}

// 简单代码任务（写个函数）：即使 scorePath 门槛极低也不应事前升云，
// 本地模型实测胜任单函数任务，避免无谓云费用。
func TestDecideSimpleCodeStaysLocal(t *testing.T) {
	svc := newCloudEscalationSvc(true)
	svc.SetComplexityCloud(true, 5, 0.05) // 门槛极低：仅靠分类器抑制升云

	in := iface.RoutingInput{
		RequestRecordID: "req-simple-code", RequestID: "req-simple-code",
		Messages: []iface.Message{{Role: "user", Content: "用 Python 写一个函数计算斐波那契数列第 n 项"}},
	}
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "local" {
		t.Errorf("simple code should stay local, got %s", plan.Candidates[0].ModelID)
	}
}

// 复杂代码任务（系统级并发设计）：应正常事前升云到云模型。
func TestDecideComplexCodeEscalates(t *testing.T) {
	svc := newCloudEscalationSvc(true)
	// 门槛设为生产值附近：复杂代码即使 scorePath 不达标，也应靠分类器主动升云。
	svc.SetComplexityCloud(true, 30, 0.5)

	in := iface.RoutingInput{
		RequestRecordID: "req-complex-code", RequestID: "req-complex-code",
		Messages: []iface.Message{{Role: "user", Content: "设计一个高并发秒杀系统的架构，说明限流与消息队列削峰策略"}},
	}
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Candidates[0].ModelID != "cloud" {
		t.Errorf("complex code should escalate to cloud, got %s", plan.Candidates[0].ModelID)
	}
}

// 结构化 Prompt 改写会往文本里注入"代码/必须/不得"等模板词。复杂度分析必须
// 基于改写前原文（AnalysisMessages），否则纯闲聊"你是谁"会被误抬到 simple。
func TestDecideComplexityUsesOriginalMessagesWhenPresent(t *testing.T) {
	svc := newCloudEscalationSvc(true)

	// 原文是纯闲聊；改写后文本含 codeSignals("代码")与 constraintSignals("必须/不得")。
	rewritten := `(角色设定)
通用人工智能助手
(任务目标)
回答用户关于自身身份的问题
(约束条件)
必须直接回答，不得使用代码块
(输出格式)
以自然语言回复`

	in := iface.RoutingInput{
		RequestRecordID: "req-original-complexity", RequestID: "req-original-complexity",
		Messages:         []iface.Message{{Role: "user", Content: rewritten}},
		AnalysisMessages: []iface.Message{{Role: "user", Content: "你是谁"}},
	}
	plan, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	// 基于原文"你是谁"：signals=0 → trivial。若误用改写文本会因"代码"变 simple。
	if plan.Complexity != string(rtypes.ComplexityTrivial) {
		t.Errorf("complexity = %s, want trivial based on original message", plan.Complexity)
	}

	// 对照：未提供原文时必须回退到 Messages，仍按改写文本判定（不破坏既有调用方）。
	in.AnalysisMessages = nil
	plan2, err := svc.Decide(context.Background(), in)
	if err != nil {
		t.Fatalf("decide fallback: %v", err)
	}
	if plan2.Complexity != string(rtypes.ComplexitySimple) {
		t.Errorf("fallback complexity = %s, want simple based on rewritten text", plan2.Complexity)
	}
}
