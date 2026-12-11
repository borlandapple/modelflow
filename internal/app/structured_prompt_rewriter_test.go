package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	"github.com/modelflow/modelflow/internal/prompt/rewriter"
)

type fakePromptRewriter struct {
	out    *rewriter.Output
	err    error
	inputs []rewriter.Input
}

func (f *fakePromptRewriter) Rewrite(_ context.Context, in rewriter.Input) (*rewriter.Output, error) {
	f.inputs = append(f.inputs, in)
	return f.out, f.err
}

const rewrittenPrompt = `(角色设定)
资深后端专家
(任务目标)
审查代码
(上下文信息)
高并发物流模块
(约束条件)
保留原有入库逻辑
(输出格式)
问题描述-风险等级-修复建议`

func TestChatAutoUsesRewrittenPromptBeforeRouting(t *testing.T) {
	exec := &fakeExec{}
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	svc := newAutoSvc(t, exec, router, &fakeBudget{})
	rw := &fakePromptRewriter{out: &rewriter.Output{
		Succeeded: true, Structured: rewrittenPrompt, Model: "qwen3.5:9b",
	}}
	svc.SetPromptRewriter(rw)

	req := autoReq()
	req.Messages = []gwife.Message{
		{Role: "system", Content: "保持专业"},
		{Role: "user", Content: "帮我看看这段 Python 代码"},
	}
	resp, err := svc.ChatCompletion(context.Background(), req)
	if err != nil {
		t.Fatalf("ChatCompletion: %v", err)
	}

	if len(rw.inputs) != 1 {
		t.Fatalf("rewriter calls = %d, want 1", len(rw.inputs))
	}
	if rw.inputs[0].RawPrompt != "帮我看看这段 Python 代码" {
		t.Errorf("raw prompt = %q", rw.inputs[0].RawPrompt)
	}
	if rw.inputs[0].SystemContext != "保持专业" {
		t.Errorf("system context = %q", rw.inputs[0].SystemContext)
	}
	if len(router.inputs) != 1 {
		t.Fatalf("router calls = %d", len(router.inputs))
	}
	got := router.inputs[0].Messages[len(router.inputs[0].Messages)-1].Content
	if got != rewrittenPrompt {
		t.Errorf("routed prompt = %q, want rewritten prompt", got)
	}
	// 复杂度分析必须用改写前原文，避免五段式模板词污染信号计数。
	analysis := router.inputs[0].AnalysisMessages
	if len(analysis) == 0 {
		t.Fatal("AnalysisMessages empty, want original prompt for complexity analysis")
	}
	if got := analysis[len(analysis)-1].Content; got != "帮我看看这段 Python 代码" {
		t.Errorf("analysis prompt = %q, want original prompt", got)
	}
	if !strings.Contains(strings.Join(resp.Warnings, " "), "prompt structured by local model qwen3.5:9b") {
		t.Errorf("warnings = %v", resp.Warnings)
	}
	// 入参不得被改写（Messages 是共享底层数组的切片）。
	if req.Messages[1].Content != "帮我看看这段 Python 代码" {
		t.Error("caller's messages were mutated")
	}
}

func TestChatAutoFallsBackToOriginalOnRewriteFailure(t *testing.T) {
	router := &fakeRouter{plan: plan(target("m1", "p1", "gpt-a"))}
	svc := newAutoSvc(t, &fakeExec{}, router, &fakeBudget{})
	rw := &fakePromptRewriter{out: &rewriter.Output{Succeeded: false, SkipReason: "model_call_failed"}}
	svc.SetPromptRewriter(rw)

	req := autoReq()
	resp, err := svc.ChatCompletion(context.Background(), req)
	if err != nil {
		t.Fatalf("ChatCompletion: %v", err)
	}
	if len(router.inputs) != 1 || router.inputs[0].Messages[0].Content != "hello" {
		t.Errorf("original prompt not preserved: %+v", router.inputs)
	}
	if strings.Contains(strings.Join(resp.Warnings, " "), "prompt structured") {
		t.Errorf("unexpected rewrite warning on failure: %v", resp.Warnings)
	}
}

func TestRewriteSkippedForExplicitModelAndRewriteError(t *testing.T) {
	svc := newAutoSvc(t, &fakeExec{}, &fakeRouter{}, &fakeBudget{})
	rw := &fakePromptRewriter{err: errors.New("unavailable")}
	svc.SetPromptRewriter(rw)

	explicit := gwife.ChatRequest{Model: "gpt-a", Messages: []gwife.Message{{Role: "user", Content: "hello"}}}
	svc.rewriteForAuto(context.Background(), &explicit)
	if len(rw.inputs) != 0 {
		t.Error("explicit model request must not be rewritten")
	}

	auto := autoReq()
	svc.rewriteForAuto(context.Background(), &auto)
	if len(rw.inputs) != 1 {
		t.Fatal("auto request should invoke rewriter even when it fails")
	}
	value, ok := auto.Metadata[promptRewriteMetadataKey].(map[string]any)
	if !ok || value["reason"] != "unavailable" {
		t.Errorf("rewrite metadata = %v", auto.Metadata)
	}
}
