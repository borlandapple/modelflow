package app

import (
	"context"
	"strings"
	"testing"
	"time"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	qualityiface "github.com/modelflow/modelflow/internal/quality/interface"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

func appErr503() error {
	return apperrors.New(apperrors.ErrProviderUnavailable, "503 on upgrade candidate", nil)
}

type fakeQuality struct {
	results  []*qualityiface.QualityResult // 按调用顺序；超出则 CONTINUE
	requests []qualityiface.QualityRequest
	err      error
}

func (f *fakeQuality) Evaluate(_ context.Context, req qualityiface.QualityRequest) (*qualityiface.QualityResult, error) {
	f.requests = append(f.requests, req)
	if f.err != nil {
		return nil, f.err
	}
	i := len(f.requests) - 1
	if i < len(f.results) {
		return f.results[i], nil
	}
	return &qualityiface.QualityResult{Score: 100, Passed: true,
		FailureCategory: qtypes.CategoryNone, UpgradeDecision: qtypes.DecisionContinue}, nil
}

func passed(score float64) *qualityiface.QualityResult {
	return &qualityiface.QualityResult{Score: score, Passed: true,
		FailureCategory: qtypes.CategoryNone, UpgradeDecision: qtypes.DecisionContinue}
}

func failed(cat qtypes.FailureCategory, dec qtypes.UpgradeDecision, score float64) *qualityiface.QualityResult {
	return &qualityiface.QualityResult{Score: score, Passed: false, FailureCategory: cat,
		UpgradeDecision: dec, Details: []string{string(cat) + ": example violation"}}
}

func newQualitySvc(exec *fakeExec, router *fakeRouter, q *fakeQuality) *ChatService {
	return NewChatService(exec, nil, &fakeMeter{cost: 0.05}, &fakeBudget{}, router, q)
}

func TestQualityUpgradePath(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	q := &fakeQuality{results: []*qualityiface.QualityResult{
		failed(qtypes.CategoryStructureError, qtypes.DecisionUpgradeNeeded, 0),
		passed(100),
	}}
	s := newQualitySvc(exec, router, q)

	resp, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	if err != nil {
		t.Fatalf("chatAuto: %v", err)
	}
	if resp.Model != "gpt-b" {
		t.Errorf("model = %s, want upgraded gpt-b", resp.Model)
	}
	if len(exec.calls) != 2 {
		t.Errorf("calls = %v, want 2 (primary + upgrade)", exec.calls)
	}
	if len(q.requests) != 2 || q.requests[1].ModelID != "m2" {
		t.Fatalf("quality requests = %d, second model wrong", len(q.requests))
	}
	joined := strings.Join(resp.Warnings, " | ")
	if !strings.Contains(joined, "upgrading") || !strings.Contains(joined, "upgraded to gpt-b") {
		t.Errorf("warnings missing upgrade trail: %s", joined)
	}
}

func TestQualityUpgradeDoubleFailStillBelowThreshold(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	q := &fakeQuality{results: []*qualityiface.QualityResult{
		failed(qtypes.CategoryRuleViolation, qtypes.DecisionUpgradeNeeded, 40),
		failed(qtypes.CategorySemanticPoor, qtypes.DecisionUpgradeNeeded, 30),
	}}
	s := newQualitySvc(exec, router, q)

	resp, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	if err != nil {
		t.Fatalf("must deliver output even when quality still fails: %v", err)
	}
	if resp.Model != "gpt-b" {
		t.Errorf("model = %s, want the upgraded (later) attempt", resp.Model)
	}
	if len(exec.calls) != 2 {
		t.Errorf("must not escalate twice, calls = %v", exec.calls)
	}
	if !strings.Contains(strings.Join(resp.Warnings, "|"), "still below quality threshold") {
		t.Errorf("warnings = %v", resp.Warnings)
	}
}

func TestQualityUpgradeCandidateCallFailsDeliversOriginal(t *testing.T) {
	exec := &fakeExec{steps: []execStep{
		{result: &providertypes.ProviderResult{Content: "original"}},
		{}, // default executor step for upgrade would succeed; inject error below
	}}
	exec.steps[1] = execStep{err: appErr503()}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	q := &fakeQuality{results: []*qualityiface.QualityResult{
		failed(qtypes.CategoryCodeTestFailed, qtypes.DecisionUpgradeNeeded, 0),
	}}
	s := newQualitySvc(exec, router, q)

	resp, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	if err != nil {
		t.Fatalf("should fall back to original output: %v", err)
	}
	if resp.Model != "gpt-a" || resp.Choices[0].Message.Content != "original" {
		t.Errorf("model=%s content=%q, want original gpt-a", resp.Model, resp.Choices[0].Message.Content)
	}
	if len(q.requests) != 1 {
		t.Errorf("upgrade call failed, no second evaluation expected, got %d", len(q.requests))
	}
	if !strings.Contains(strings.Join(resp.Warnings, "|"), "keep original output") {
		t.Errorf("warnings = %v", resp.Warnings)
	}
}

func TestQualityAcceptWithWarningNoUpgrade(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(
		target("m1", "p1", "gpt-a"),
		target("m2", "p2", "gpt-b"),
	)}
	q := &fakeQuality{results: []*qualityiface.QualityResult{
		{Score: 81, Passed: true, FailureCategory: qtypes.CategoryPartialOK,
			UpgradeDecision: qtypes.DecisionAcceptWithWarn},
	}}
	s := newQualitySvc(exec, router, q)

	resp, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(exec.calls) != 1 {
		t.Errorf("PARTIAL_OK must not trigger upgrade, calls = %v", exec.calls)
	}
	if !strings.Contains(strings.Join(resp.Warnings, "|"), "quality PARTIAL_OK") {
		t.Errorf("warnings = %v", resp.Warnings)
	}
}

func TestQualityErrorIsNonBlocking(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	q := &fakeQuality{err: context.DeadlineExceeded}
	s := newQualitySvc(exec, router, q)

	resp, err := s.chatAuto(context.Background(), autoReq(), testRec(), time.Now())
	if err != nil {
		t.Fatalf("quality internal error must not fail request: %v", err)
	}
	if resp.Model != "gpt-a" {
		t.Errorf("model = %s", resp.Model)
	}
}

func TestExplicitModelQualityDowngradesUpgrade(t *testing.T) {
	exec := &fakeExec{healthy: []string{"p1"}} // resolve 兜底：唯一健康 provider
	q := &fakeQuality{results: []*qualityiface.QualityResult{
		failed(qtypes.CategoryStructureError, qtypes.DecisionUpgradeNeeded, 0),
	}}
	s := NewChatService(exec, nil, nil, nil, nil, q) // router nil → 显式路径

	req := gwife.ChatRequest{
		Model:     "gpt-x",
		Messages:  []gwife.Message{{Role: "user", Content: "hi"}},
		RequestID: "req-exp-1",
	}
	resp, err := s.ChatCompletion(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(exec.calls) != 1 {
		t.Errorf("explicit path must not escalate, calls = %v", exec.calls)
	}
	if !strings.Contains(strings.Join(resp.Warnings, "|"), "no upgrade candidates for explicit model") {
		t.Errorf("warnings = %v", resp.Warnings)
	}
}

func TestQualityRequestBuildsSchemaAndHints(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	q := &fakeQuality{}
	s := newQualitySvc(exec, router, q)

	req := autoReq()
	req.ResponseFormat = &gwife.ResponseFormat{
		Type: "json_schema",
		JSONSchema: map[string]any{
			"name":   "answer",
			"schema": map[string]any{"type": "object", "required": []any{"answer"}},
		},
	}
	req.Metadata = map[string]any{
		"modelflow_quality": map[string]any{
			"required_keywords": []any{"发票"},
			"required_sections": []any{"总结"},
			"code_language":     "go",
		},
	}
	if _, err := s.chatAuto(context.Background(), req, testRec(), time.Now()); err != nil {
		t.Fatal(err)
	}
	got := q.requests[0]
	if got.OutputFormat != "json" {
		t.Errorf("OutputFormat = %s", got.OutputFormat)
	}
	if got.JSONSchema == nil || got.JSONSchema["type"] != "object" {
		t.Errorf("inner schema not extracted: %v", got.JSONSchema)
	}
	if len(got.RequiredKeywords) != 1 || got.RequiredKeywords[0] != "发票" {
		t.Errorf("keywords = %v", got.RequiredKeywords)
	}
	if got.CodeLanguage != "go" || len(got.RequiredSections) != 1 {
		t.Errorf("hints = %+v", got)
	}
	if got.RequestRecordID != "rec-uuid-1" || got.ModelID != "m1" {
		t.Errorf("ids = %+v", got)
	}
}

func TestQualityStreamEvaluatesAfterCompletion(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	q := &fakeQuality{results: []*qualityiface.QualityResult{
		failed(qtypes.CategorySemanticPoor, qtypes.DecisionUpgradeNeeded, 20), // 流式不升级
	}}
	s := newQualitySvc(exec, router, q)

	ch := make(chan *gwife.ChatChunk, 16)
	err := s.chatAutoStream(context.Background(), autoReq(), testRec(), time.Now(), ch)
	close(ch)
	if err != nil {
		t.Fatalf("stream must not fail on quality issues: %v", err)
	}
	if len(q.requests) != 1 || !strings.Contains(q.requests[0].ModelOutput, "stream-ok") {
		t.Fatalf("quality requests = %+v", q.requests)
	}
	if len(exec.calls) != 1 {
		t.Errorf("streaming must not escalate, calls = %v", exec.calls)
	}
}

// appErr503 构造一个可切换的 Provider 错误（helper 单独函数避免 import cycle 噪声）。
