package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	budgettypes "github.com/modelflow/modelflow/internal/budget/types"
	costtypes "github.com/modelflow/modelflow/internal/cost/types"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	routeriface "github.com/modelflow/modelflow/internal/router/interface"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// --- fakes ---

type execStep struct {
	result *providertypes.ProviderResult
	err    error
	chunks []*providertypes.StreamChunk // 仅流式：转发这些 chunk 后返回 err
}

type fakeExec struct {
	steps   []execStep
	calls   []string // provider ids in call order
	healthy []string // ListHealthy 覆盖值；空则默认两个
}

func (f *fakeExec) step(i int) execStep {
	if i < len(f.steps) {
		return f.steps[i]
	}
	return execStep{}
}

func (f *fakeExec) Execute(_ context.Context, providerID string, req providertypes.ProviderRequest) (*providertypes.ProviderResult, error) {
	i := len(f.calls)
	f.calls = append(f.calls, providerID)
	s := f.step(i)
	if s.err != nil {
		return nil, s.err
	}
	if s.result != nil {
		return s.result, nil
	}
	return &providertypes.ProviderResult{Content: "ok-" + req.Model, FinishReason: "stop"}, nil
}

func (f *fakeExec) ExecuteStream(_ context.Context, providerID string, req providertypes.ProviderRequest, ch chan<- *providertypes.StreamChunk) error {
	i := len(f.calls)
	f.calls = append(f.calls, providerID)
	s := f.step(i)
	// 与真实 ProviderManager 一致：返回前必须关闭 chunk 通道，否则消费端 range 不退出。
	defer close(ch)
	for _, c := range s.chunks {
		ch <- c
	}
	if s.err != nil {
		return s.err
	}
	if len(s.chunks) == 0 {
		ch <- &providertypes.StreamChunk{Delta: "stream-ok-" + req.Model, Final: true}
	}
	return nil
}

func (f *fakeExec) ListHealthy(context.Context) ([]string, error) {
	if len(f.healthy) > 0 {
		return f.healthy, nil
	}
	return []string{"p1", "p2"}, nil
}

type fakeRouter struct {
	plan   *routeriface.RoutingPlan
	err    error
	inputs []routeriface.RoutingInput
}

func (f *fakeRouter) Decide(_ context.Context, in routeriface.RoutingInput) (*routeriface.RoutingPlan, error) {
	f.inputs = append(f.inputs, in)
	if f.err != nil {
		return nil, f.err
	}
	return f.plan, nil
}

type fakeMeter struct{ cost float64 }

func (f *fakeMeter) Predict(context.Context, string, int, int) (*costtypes.Prediction, error) {
	return &costtypes.Prediction{TotalCost: f.cost}, nil
}
func (f *fakeMeter) Record(context.Context, *costtypes.UsageInput) (*costtypes.UsageRecord, error) {
	return &costtypes.UsageRecord{}, nil
}
func (f *fakeMeter) Query(context.Context, costtypes.UsageFilter) ([]*costtypes.UsageRecord, error) {
	return nil, nil
}
func (f *fakeMeter) Summarize(context.Context, costtypes.UsageFilter) (*costtypes.UsageSummary, error) {
	return &costtypes.UsageSummary{}, nil
}

type fakeBudget struct {
	reserveErr error
	settled    float64
	released   int
}

func (f *fakeBudget) Check(context.Context, string, float64) error { return nil }
func (f *fakeBudget) Reserve(_ context.Context, _, _ string, _ float64) (*budgettypes.Reservation, error) {
	if f.reserveErr != nil {
		return nil, f.reserveErr
	}
	return &budgettypes.Reservation{ID: "res-1"}, nil
}
func (f *fakeBudget) Settle(_ context.Context, _ string, actual float64) error {
	f.settled = actual
	return nil
}
func (f *fakeBudget) Release(context.Context, string) error {
	f.released++
	return nil
}

func plan(cands ...routeriface.ModelTarget) *routeriface.RoutingPlan {
	return &routeriface.RoutingPlan{
		DecisionID: "dec-1", Complexity: "medium",
		Candidates: cands, EstimatedCost: 0.05, EstimatedLatencyMs: 1000,
	}
}

func target(modelID, providerID, ext string) routeriface.ModelTarget {
	return routeriface.ModelTarget{ModelID: modelID, ProviderID: providerID, ExternalModel: ext, DisplayName: ext}
}

func autoReq() gwife.ChatRequest {
	return gwife.ChatRequest{
		Model:     "auto",
		Messages:  []gwife.Message{{Role: "user", Content: "hello"}},
		RequestID: "req-auto-1",
		TenantID:  "t1",
	}
}

func newAutoSvc(t *testing.T, exec *fakeExec, router *fakeRouter, budget *fakeBudget) *ChatService {
	t.Helper()
	s := NewChatService(exec, nil, &fakeMeter{cost: 0.05}, budget, router, nil)
	return s
}

func testRec() *RequestRecord {
	return &RequestRecord{ID: "rec-uuid-1", RequestID: "req-auto-1", StartedAt: time.Now()}
}

// --- tests ---

// 云候选名配错 / 账号无该模型时上游返回 model_not_found，
// AUTO 链路必须切到下一候选（本地模型）而不是直接 500。
func TestChatAutoFailoverOnModelNotFound(t *testing.T) {
	exec := &fakeExec{steps: []execStep{
		{err: apperrors.New(apperrors.ErrModelNotFound, "openai_compatible: model not found", nil)},
		{result: &providertypes.ProviderResult{Content: "local-ok", FinishReason: "stop"}},
	}}
	router := &fakeRouter{plan: plan(
		target("m-cloud", "p-cloud", "deepseek-chat"),
		target("m-local", "p-local", "qwen3.5:9b"),
	)}
	svc := newAutoSvc(t, exec, router, &fakeBudget{})

	resp, err := svc.ChatCompletion(context.Background(), autoReq())
	if err != nil {
		t.Fatalf("ChatCompletion should fall back to local candidate: %v", err)
	}
	if len(exec.calls) != 2 || exec.calls[1] != "p-local" {
		t.Errorf("calls = %v, want [p-cloud p-local]", exec.calls)
	}
	if resp.Model != "qwen3.5:9b" || resp.Choices[0].Message.Content != "local-ok" {
		t.Errorf("response = %+v, want local candidate output", resp)
	}
}

func TestChatAutoFirstCandidateSuccess(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	bud := &fakeBudget{}
	s := newAutoSvc(t, exec, router, bud)

	resp, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	if err != nil {
		t.Fatalf("chatAuto: %v", err)
	}
	if resp.Model != "gpt-a" {
		t.Errorf("model = %s, want gpt-a", resp.Model)
	}
	if len(exec.calls) != 1 || exec.calls[0] != "p1" {
		t.Errorf("calls = %v, want [p1]", exec.calls)
	}
	if len(resp.Warnings) == 0 || !strings.Contains(resp.Warnings[0], "gpt-a") {
		t.Errorf("warnings = %v, want mention of routed model", resp.Warnings)
	}
	if len(router.inputs) != 1 || router.inputs[0].RequestRecordID != "rec-uuid-1" {
		t.Errorf("routing input = %+v", router.inputs)
	}
}

func TestChatAutoFailover503ToSecondCandidate(t *testing.T) {
	exec := &fakeExec{
		steps: []execStep{{err: apperrors.New(apperrors.ErrProviderUnavailable, "503 from p1", nil)}},
	}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	bud := &fakeBudget{}
	s := newAutoSvc(t, exec, router, bud)

	resp, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	if err != nil {
		t.Fatalf("failover should succeed on 2nd candidate: %v", err)
	}
	if resp.Model != "gpt-b" {
		t.Errorf("model = %s, want gpt-b", resp.Model)
	}
	if len(exec.calls) != 2 {
		t.Fatalf("want 2 attempts, got %v", exec.calls)
	}
	if bud.released != 1 {
		t.Errorf("failed attempt reservation should be released, released = %d", bud.released)
	}
	if bud.settled <= 0 {
		t.Error("successful attempt should settle reservation")
	}
}

func TestChatAutoAllCandidatesFail(t *testing.T) {
	exec := &fakeExec{
		steps: []execStep{
			{err: apperrors.New(apperrors.ErrProviderUnavailable, "503 a", nil)},
			{err: apperrors.New(apperrors.ErrProviderTimeout, "timeout b", nil)},
		},
	}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	_, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrProviderTimeout {
		t.Fatalf("want last error (timeout), got %v", err)
	}
	if len(exec.calls) != 2 {
		t.Errorf("want 2 attempts, got %v", exec.calls)
	}
}

func TestChatAutoNonSwitchableErrorStops(t *testing.T) {
	exec := &fakeExec{
		steps: []execStep{{err: apperrors.New(apperrors.ErrAuthFailed, "bad key", nil)}},
	}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	_, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrAuthFailed {
		t.Fatalf("want auth error, got %v", err)
	}
	if len(exec.calls) != 1 {
		t.Errorf("auth failure must not failover, calls = %v", exec.calls)
	}
}

func TestChatAutoBudgetExceededNoAttempt(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	bud := &fakeBudget{reserveErr: apperrors.New(apperrors.ErrBudgetExceeded, "limit reached", nil)}
	s := newAutoSvc(t, exec, router, bud)

	_, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrBudgetExceeded {
		t.Fatalf("want budget error, got %v", err)
	}
	if len(exec.calls) != 0 {
		t.Errorf("no provider call expected, got %v", exec.calls)
	}
}

func TestChatAutoRouterErrorPropagates(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{err: apperrors.New(apperrors.ErrNoCandidateModel, "none", nil)}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	_, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrNoCandidateModel {
		t.Fatalf("want NO_CANDIDATE_MODEL, got %v", err)
	}
	if len(exec.calls) != 0 {
		t.Errorf("no provider call expected, got %v", exec.calls)
	}
}

func TestChatAutoRespectsContextCancellation(t *testing.T) {
	exec := &fakeExec{
		steps: []execStep{{err: apperrors.New(apperrors.ErrProviderUnavailable, "503", nil)}},
	}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // 已取消：第一次失败后不得继续转移
	_, err := s.chatAuto(ctx, autoReq(), testRec(), time.Now())
	if err == nil {
		t.Fatal("expected error")
	}
	if len(exec.calls) != 1 {
		t.Errorf("cancelled ctx must stop failover, calls = %v", exec.calls)
	}
}

func TestChatCompletionWithoutRouterKeepsLegacyBehavior(t *testing.T) {
	exec := &fakeExec{}
	s := NewChatService(exec, nil, nil, nil, nil, nil) // router = nil

	// db=nil → resolve 走 ListHealthy 兜底；fake 返回 2 个健康 provider → 报 MODEL_NOT_FOUND
	_, err := s.ChatCompletion(context.Background(), autoReq())
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrModelNotFound {
		t.Fatalf("want legacy MODEL_NOT_FOUND fallback, got %v", err)
	}
	if len(exec.calls) != 0 {
		t.Errorf("no call expected, got %v", exec.calls)
	}
}

func TestSwitchableError(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{apperrors.New(apperrors.ErrProviderUnavailable, "", nil), true},
		{apperrors.New(apperrors.ErrProviderTimeout, "", nil), true},
		{apperrors.New(apperrors.ErrProviderRateLimited, "", nil), true},
		{apperrors.New(apperrors.ErrBudgetExceeded, "", nil), false},
		{apperrors.New(apperrors.ErrAuthFailed, "", nil), false},
		{apperrors.New(apperrors.ErrInvalidParam, "", nil), false},
		{errors.New("plain"), false},
		{apperrors.Wrap(apperrors.New(apperrors.ErrProviderUnavailable, "x", nil), apperrors.ErrInternal, "wrapped"), true},
	}
	for _, c := range cases {
		if got := switchableError(c.err); got != c.want {
			t.Errorf("switchableError(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

// --- streaming ---

func collectChunks(ch chan *gwife.ChatChunk) []string {
	var deltas []string
	for c := range ch {
		if len(c.Choices) > 0 && c.Choices[0].Delta.Content != "" {
			deltas = append(deltas, c.Choices[0].Delta.Content)
		}
	}
	return deltas
}

func TestChatAutoStreamSuccess(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	ch := make(chan *gwife.ChatChunk, 16)
	err := s.chatAutoStream(context.Background(), autoReq(), testRec(), time.Now(), ch)
	close(ch)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	deltas := collectChunks(ch)
	if len(deltas) != 1 || !strings.Contains(deltas[0], "stream-ok-gpt-a") {
		t.Errorf("deltas = %v, want stream content from gpt-a", deltas)
	}
	if len(exec.calls) != 1 {
		t.Errorf("calls = %v", exec.calls)
	}
}

func TestChatAutoStreamFailoverBeforeFirstChunk(t *testing.T) {
	exec := &fakeExec{steps: []execStep{
		{err: apperrors.New(apperrors.ErrProviderUnavailable, "503", nil)},
	}}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	ch := make(chan *gwife.ChatChunk, 16)
	err := s.chatAutoStream(context.Background(), autoReq(), testRec(), time.Now(), ch)
	close(ch)
	if err != nil {
		t.Fatalf("failover before first chunk should succeed, got %v", err)
	}
	deltas := collectChunks(ch)
	if len(deltas) != 1 || !strings.Contains(deltas[0], "gpt-b") {
		t.Errorf("deltas = %v, want only gpt-b content (no splice)", deltas)
	}
	if len(exec.calls) != 2 {
		t.Errorf("calls = %v, want 2", exec.calls)
	}
}

func TestChatAutoStreamNoSwitchAfterFirstChunk(t *testing.T) {
	exec := &fakeExec{steps: []execStep{
		{chunks: []*providertypes.StreamChunk{{Delta: "halfway-"}},
			err: apperrors.New(apperrors.ErrProviderUnavailable, "mid-stream 503", nil)},
		{chunks: []*providertypes.StreamChunk{{Delta: "SHOULD-NOT-APPEAR", Final: true}}},
	}}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	s := newAutoSvc(t, exec, router, &fakeBudget{})

	ch := make(chan *gwife.ChatChunk, 16)
	err := s.chatAutoStream(context.Background(), autoReq(), testRec(), time.Now(), ch)
	close(ch)
	if err == nil {
		t.Fatal("mid-stream error must surface")
	}
	deltas := strings.Join(collectChunks(ch), "")
	if !strings.Contains(deltas, "halfway-") {
		t.Errorf("forwarded chunk missing: %q", deltas)
	}
	if strings.Contains(deltas, "SHOULD-NOT-APPEAR") {
		t.Error("must not splice second model after first chunk forwarded")
	}
	if len(exec.calls) != 1 {
		t.Errorf("calls = %v, want 1 (no failover after streaming started)", exec.calls)
	}
}

func TestChatAutoStreamBudgetExceededStops(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	bud := &fakeBudget{reserveErr: apperrors.New(apperrors.ErrBudgetExceeded, "limit", nil)}
	s := newAutoSvc(t, exec, router, bud)

	ch := make(chan *gwife.ChatChunk, 4)
	err := s.chatAutoStream(context.Background(), autoReq(), testRec(), time.Now(), ch)
	close(ch)
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.ErrBudgetExceeded {
		t.Fatalf("want budget error, got %v", err)
	}
	if len(exec.calls) != 0 {
		t.Errorf("no provider call expected, got %v", exec.calls)
	}
}
