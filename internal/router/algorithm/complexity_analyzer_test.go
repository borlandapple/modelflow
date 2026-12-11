package algorithm

import (
	"fmt"
	"strings"
	"testing"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

func TestAnalyzeComplexity(t *testing.T) {
	tests := []struct {
		name        string
		inputTokens int
		content     string
		tools       int
		wantSignals int
		wantComp    rtypes.Complexity
	}{
		{"纯聊天", 50, "你好，今天天气怎么样？", 0, 0, rtypes.ComplexityTrivial},
		{"短问题", 200, "什么是 REST API？", 0, 0, rtypes.ComplexityTrivial},
		{"代码信号-英文", 100, "Write a Python function to sort a list", 0, 1, rtypes.ComplexitySimple},
		{"代码信号-围栏", 100, "解释这段代码：\n```go\nfunc main() {}\n```", 0, 1, rtypes.ComplexitySimple},
		{"代码信号-中文", 100, "帮我写一段代码处理 CSV", 0, 1, rtypes.ComplexitySimple},
		{"JSON信号", 100, "输出结果为 JSON 格式", 0, 1, rtypes.ComplexitySimple},
		{"JSON schema", 100, "extract fields per this schema please", 0, 1, rtypes.ComplexitySimple},
		{"工具调用", 100, "What is the weather?", 2, 1, rtypes.ComplexitySimple},
		{"多步骤-枚举行", 100, "任务：\n1. 读取数据\n2. 清洗\n3. 输出报告", 0, 1, rtypes.ComplexitySimple},
		{"多步骤-关键词", 100, "请一步步推理这个问题", 0, 1, rtypes.ComplexitySimple},
		{"长Prompt", 1200, "总结这篇文章", 0, 1, rtypes.ComplexitySimple},
		{"2信号-代码+JSON", 300, "Write a function and return JSON", 0, 2, rtypes.ComplexityMedium},
		{"2信号-长文+工具", 1200, "summarize with tools", 2, 2, rtypes.ComplexityMedium},
		{"代码+JSON+工具", 300, "Write a function and return JSON", 1, 3, rtypes.ComplexityComplex},
		{"全信号", 1500, "Write a function step by step, output JSON:\n1. a\n2. b", 3, 5, rtypes.ComplexityComplex},
		{"4信号", 1500, "Write the function and return JSON", 1, 4, rtypes.ComplexityComplex},
		{"vision 不计入信号", 100, "看图 image_url 分析一下", 0, 0, rtypes.ComplexityTrivial},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msgs := []Message{{Role: "user", Content: tt.content}}
			p := AnalyzeComplexity(tt.inputTokens, msgs, tt.tools)
			if p.SignalCount != tt.wantSignals {
				t.Errorf("SignalCount = %d, want %d (profile %+v)", p.SignalCount, tt.wantSignals, p)
			}
			if p.Complexity != tt.wantComp {
				t.Errorf("Complexity = %s, want %s", p.Complexity, tt.wantComp)
			}
		})
	}
}

func TestComplexityFromSignals(t *testing.T) {
	cases := []struct {
		n    int
		want rtypes.Complexity
	}{
		{0, rtypes.ComplexityTrivial},
		{1, rtypes.ComplexitySimple},
		{2, rtypes.ComplexityMedium},
		{3, rtypes.ComplexityComplex},
		{5, rtypes.ComplexityComplex},
	}
	for _, c := range cases {
		if got := rtypes.ComplexityFromSignals(c.n); got != c.want {
			t.Errorf("ComplexityFromSignals(%d) = %s, want %s", c.n, got, c.want)
		}
	}
}

func TestMultiSystemMessages(t *testing.T) {
	msgs := []Message{
		{Role: "system", Content: "You are a helpful assistant."},
		{Role: "user", Content: fmt.Sprintf("%s", strings.Repeat("x ", 50))},
	}
	p := AnalyzeComplexity(60, msgs, 0)
	if p.Complexity != rtypes.ComplexityTrivial {
		t.Errorf("expected trivial, got %s (%+v)", p.Complexity, p)
	}
}
