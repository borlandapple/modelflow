package algorithm

import (
	"testing"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

func TestScoreComplexitySimpleChat(t *testing.T) {
	got := ScoreComplexity(rtypes.ComplexityTrivial, 30,
		[]Message{{Role: "user", Content: "你好，今天天气怎么样？"}}, 0)
	if got.Level != rtypes.ComplexityTrivial {
		t.Errorf("level = %s, want trivial", got.Level)
	}
	if got.Score >= 30 {
		t.Errorf("short chat score = %.2f, want < 30", got.Score)
	}
	if got.BaseScore != got.Score || got.FinalScore != got.Score {
		t.Errorf("base/final score should mirror score: %+v", got)
	}
	if got.Confidence < 0 || got.Confidence > 1 {
		t.Errorf("confidence = %.3f out of [0,1]", got.Confidence)
	}
	if got.ConfidenceLevel == "" {
		t.Error("confidence level should be set")
	}
}

func TestScoreComplexityMultiSignalRequest(t *testing.T) {
	content := "任务：\n1. 读取代码并分析\n2. 比较两种实现\n3. 输出 JSON schema\n必须精确，如果失败则重试"
	got := ScoreComplexity(rtypes.ComplexityComplex, 1500,
		[]Message{
			{Role: "system", Content: "You are a helpful assistant."},
			{Role: "user", Content: content},
		}, 2)

	if got.Score <= 30 {
		t.Errorf("multi-signal score = %.2f, want > 30", got.Score)
	}
	if got.Score < 0 || got.Score > 100 {
		t.Errorf("score = %.2f out of [0,100]", got.Score)
	}
	// 8 维各自在 0-100
	d := got.Dimensions
	for name, v := range map[string]float64{
		"steps": d.Steps, "reasoning": d.Reasoning, "constraints": d.Constraints,
		"input": d.Input, "domain": d.Domain, "output": d.Output,
		"context": d.Context, "precision": d.Precision,
	} {
		if v < 0 || v > 100 {
			t.Errorf("dimension %s = %.2f out of [0,100]", name, v)
		}
	}
	if d.Steps < 50 {
		t.Errorf("steps = %.2f, want >= 50 for enumerated steps", d.Steps)
	}
	if d.Output < 50 {
		t.Errorf("output = %.2f, want >= 50 for JSON output", d.Output)
	}
	if len(got.Adjustments) == 0 {
		t.Error("adjustments should record matched rules for audit")
	}
}

func TestScoreComplexityConfidenceGrowsWithStructure(t *testing.T) {
	weak := ScoreComplexity(rtypes.ComplexityTrivial, 20,
		[]Message{{Role: "user", Content: "你好"}}, 0)
	strong := ScoreComplexity(rtypes.ComplexityComplex, 800,
		[]Message{{Role: "user", Content: "输出 JSON schema：\n1. 分析\n2. 比较\n必须精确"}}, 2)
	if strong.Confidence <= weak.Confidence {
		t.Errorf("structured request confidence %.3f should exceed weak %.3f",
			strong.Confidence, weak.Confidence)
	}
}

func TestAnalyzeComplexityFillsResult(t *testing.T) {
	p := AnalyzeComplexity(50, []Message{{Role: "user", Content: "什么是 REST API？"}}, 0)
	if p.Result == nil {
		t.Fatal("AnalyzeComplexity should fill Result")
	}
	if p.Result.Level != p.Complexity {
		t.Errorf("Result.Level = %s, profile.Complexity = %s", p.Result.Level, p.Complexity)
	}
}

func TestScoreComplexityLevelFollowsCaller(t *testing.T) {
	// Score 与等级口径并存：传入的 level 原样保留，不被 8 维分数覆盖。
	for _, level := range []rtypes.Complexity{
		rtypes.ComplexityTrivial, rtypes.ComplexitySimple,
		rtypes.ComplexityMedium, rtypes.ComplexityComplex,
	} {
		got := ScoreComplexity(level, 100, []Message{{Role: "user", Content: "test"}}, 0)
		if got.Level != level {
			t.Errorf("level = %s, want %s", got.Level, level)
		}
	}
}
