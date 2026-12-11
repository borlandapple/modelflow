package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

func newSvc() *QualityService { return NewQualityService(nil, 0) }

func eval(t *testing.T, req qiface.QualityRequest) *qiface.QualityResult {
	t.Helper()
	res, err := newSvc().Evaluate(context.Background(), req)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	return res
}

func TestEvaluateStructure(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"answer": map[string]any{"type": "string"},
		},
		"required": []any{"answer"},
	}

	t.Run("空输出 STRUCTURE_ERROR", func(t *testing.T) {
		res := eval(t, qiface.QualityRequest{ModelOutput: "", OutputFormat: "json"})
		if res.FailureCategory != qtypes.CategoryStructureError || res.Score != 0 || res.Passed {
			t.Errorf("res = %+v", res)
		}
		if res.UpgradeDecision != qtypes.DecisionUpgradeNeeded {
			t.Errorf("decision = %s, want UPGRADE_NEEDED", res.UpgradeDecision)
		}
	})

	t.Run("非法 JSON", func(t *testing.T) {
		res := eval(t, qiface.QualityRequest{ModelOutput: "{oops", OutputFormat: "json"})
		if res.FailureCategory != qtypes.CategoryStructureError {
			t.Errorf("category = %s", res.FailureCategory)
		}
	})

	t.Run("schema 不合规", func(t *testing.T) {
		res := eval(t, qiface.QualityRequest{
			ModelOutput: `{"wrong":1}`, JSONSchema: schema, OutputFormat: "json",
		})
		if res.FailureCategory != qtypes.CategoryStructureError || res.Score != 0 {
			t.Errorf("res = %+v", res)
		}
		if len(res.Details) == 0 || !strings.Contains(res.Details[0], "json_schema") {
			t.Errorf("details = %v", res.Details)
		}
	})

	t.Run("schema 合规", func(t *testing.T) {
		res := eval(t, qiface.QualityRequest{
			ModelOutput: `{"answer":"42"}`, JSONSchema: schema, OutputFormat: "json",
		})
		if !res.Passed || res.FailureCategory != qtypes.CategoryNone {
			t.Errorf("res = %+v", res)
		}
		if res.UpgradeDecision != qtypes.DecisionContinue {
			t.Errorf("decision = %s", res.UpgradeDecision)
		}
	})

	t.Run("围栏未闭合", func(t *testing.T) {
		res := eval(t, qiface.QualityRequest{ModelOutput: "```go\nfmt.Println(1)"})
		if res.FailureCategory != qtypes.CategoryStructureError {
			t.Errorf("category = %s", res.FailureCategory)
		}
	})
}

func TestEvaluateSemanticRules(t *testing.T) {
	t.Run("关键词半缺失 → score 81.25 → PARTIAL_OK", func(t *testing.T) {
		res := eval(t, qiface.QualityRequest{
			ModelOutput:      `{"answer":"ok"}`,
			OutputFormat:     "json",
			RequiredKeywords: []string{"ok", "不存在"},
		})
		if res.FailureCategory != qtypes.CategoryPartialOK {
			t.Errorf("category = %s res=%+v", res.FailureCategory, res)
		}
		if !res.Passed {
			t.Error("score above threshold should still pass")
		}
		if res.UpgradeDecision != qtypes.DecisionAcceptWithWarn {
			t.Errorf("decision = %s, want ACCEPT_WITH_WARNING", res.UpgradeDecision)
		}
	})

	t.Run("纯文本无 hint → 默认通过", func(t *testing.T) {
		res := eval(t, qiface.QualityRequest{ModelOutput: "你好！很高兴为你服务。"})
		if res.FailureCategory != qtypes.CategoryNone || !res.Passed || res.Score != 100 {
			t.Errorf("res = %+v", res)
		}
	})

	t.Run("JSON 段全失败压不过阈值 → RULE_VIOLATION 升级", func(t *testing.T) {
		// 无结构段检查（text 但要求 json 失败）→ 仅 semantic 段适用
		res := eval(t, qiface.QualityRequest{
			ModelOutput:      "完全无关的内容",
			RequiredKeywords: []string{"报表", "图表", "汇总"},
			RequiredSections: []string{"Conclusion"},
		})
		if res.FailureCategory != qtypes.CategoryRuleViolation {
			t.Errorf("category = %s score=%v res=%+v", res.FailureCategory, res.Score, res)
		}
		if res.UpgradeDecision != qtypes.DecisionUpgradeNeeded {
			t.Errorf("decision = %s", res.UpgradeDecision)
		}
	})
}

func TestEvaluateCodeSection(t *testing.T) {
	t.Run("合法 Go 代码通过", func(t *testing.T) {
		code := "```go\npackage main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"hi\") }\n```\n"
		res := eval(t, qiface.QualityRequest{ModelOutput: code})
		var codeCheck *qtypes.CheckDetail
		for i := range res.Checks {
			if strings.HasPrefix(res.Checks[i].Name, "compile:go") {
				codeCheck = &res.Checks[i]
			}
		}
		if codeCheck == nil {
			t.Fatalf("no compile check recorded: %+v", res.Checks)
		}
		if codeCheck.Skipped {
			t.Skipf("go toolchain unavailable: %s", codeCheck.Detail)
		}
		if !codeCheck.Passed {
			t.Errorf("valid go code failed: %s", codeCheck.Detail)
		}
	})

	t.Run("非法 Go 代码 → CODE_TEST_FAILED", func(t *testing.T) {
		code := "```go\npackage main\n\nfunc main() { undefinedFn()\n```\n"
		res := eval(t, qiface.QualityRequest{ModelOutput: code})
		if res.FailureCategory == qtypes.CategoryNone && res.Passed {
			// toolchain missing → skipped → pass acceptable
			skipped := false
			for _, c := range res.Checks {
				if c.Skipped {
					skipped = true
				}
			}
			if !skipped {
				t.Errorf("invalid go code should fail, res=%+v", res)
			}
		}
		if res.FailureCategory == qtypes.CategoryCodeTestFailed {
			if res.UpgradeDecision != qtypes.DecisionUpgradeNeeded {
				t.Errorf("decision = %s", res.UpgradeDecision)
			}
		}
	})

	t.Run("无 package 的片段 skipped", func(t *testing.T) {
		code := "```go\nfunc add(a, b int) int { return a + b }\n```\n"
		res := eval(t, qiface.QualityRequest{ModelOutput: code})
		for _, c := range res.Checks {
			if strings.HasPrefix(c.Name, "compile:go") && !c.Skipped {
				t.Errorf("snippet without package should skip, got passed=%v detail=%s", c.Passed, c.Detail)
			}
		}
	})
}

func TestDecideTable(t *testing.T) {
	cases := []struct {
		passed bool
		cat    qtypes.FailureCategory
		want   qtypes.UpgradeDecision
	}{
		{true, qtypes.CategoryNone, qtypes.DecisionContinue},
		{false, qtypes.CategoryStructureError, qtypes.DecisionUpgradeNeeded},
		{false, qtypes.CategoryRuleViolation, qtypes.DecisionUpgradeNeeded},
		{false, qtypes.CategoryCodeTestFailed, qtypes.DecisionUpgradeNeeded},
		{false, qtypes.CategorySemanticPoor, qtypes.DecisionUpgradeNeeded},
		{true, qtypes.CategoryPartialOK, qtypes.DecisionAcceptWithWarn},
		{false, qtypes.CategoryUnknown, qtypes.DecisionAcceptWithWarn},
	}
	for _, c := range cases {
		if got := Decide(c.passed, c.cat); got != c.want {
			t.Errorf("Decide(%v, %s) = %s, want %s", c.passed, c.cat, got, c.want)
		}
	}
}

func TestSectionScoreRenormalization(t *testing.T) {
	// 仅 semantic 段失败一半：50 分（无其他段）
	details := []qtypes.CheckDetail{
		{Section: qtypes.SectionSemantic, Name: "keyword:a", Passed: true},
		{Section: qtypes.SectionSemantic, Name: "keyword:b", Passed: false},
	}
	if got := sectionScore(details); got != 50 {
		t.Errorf("semantic-only score = %v, want 50", got)
	}

	// structure 全过(100*50) + semantic 半(50*30) → (5000+1500)/80 = 81.25
	details = append(details,
		qtypes.CheckDetail{Section: qtypes.SectionStructure, Name: "json_parse", Passed: true},
		qtypes.CheckDetail{Section: qtypes.SectionStructure, Name: "fence_closure", Passed: true},
	)
	if got := sectionScore(details); got != 81.25 {
		t.Errorf("mixed score = %v, want 81.25", got)
	}

	// structure 失败一票否决 → 0
	details = append(details, qtypes.CheckDetail{Section: qtypes.SectionStructure, Name: "json_schema", Passed: false})
	if got := sectionScore(details); got != 0 {
		t.Errorf("structure-fail score = %v, want 0", got)
	}

	// skipped 不参与
	details = []qtypes.CheckDetail{
		{Section: qtypes.SectionCode, Name: "compile:rust", Skipped: true},
		{Section: qtypes.SectionSemantic, Name: "keyword:a", Passed: false},
	}
	if got := sectionScore(details); got != 0 {
		t.Errorf("skipped-excluded score = %v, want 0", got)
	}

	// 无适用段 → 100
	if got := sectionScore(nil); got != 100 {
		t.Errorf("empty score = %v, want 100", got)
	}
}

// --- P1-1：LLM Judge ---

type fakeJudge struct {
	output *qiface.JudgeOutput
	err    error
	calls  int
	input  qiface.JudgeInput
}

func (f *fakeJudge) Evaluate(_ context.Context, in qiface.JudgeInput) (*qiface.JudgeOutput, error) {
	f.calls++
	f.input = in
	return f.output, f.err
}

func judgeOutput(content string) *qiface.JudgeOutput {
	return &qiface.JudgeOutput{
		Content: content, InputTokens: 900, OutputTokens: 100, TotalTokens: 1000,
		Cost: 0.0123, LatencyMs: 42, Model: "qwen3.5:9b",
	}
}

func findCheck(res *qiface.QualityResult, name string) *qtypes.CheckDetail {
	for i := range res.Checks {
		if res.Checks[i].Name == name {
			return &res.Checks[i]
		}
	}
	return nil
}

func TestJudgeFailLowersScoreAndExplains(t *testing.T) {
	judge := &fakeJudge{output: judgeOutput(
		`{"score":10,"result":"fail","reason":"未回答任务中的关键条件","evidence":"输出只讨论了天气"}`)}
	svc := NewQualityService(nil, 0, judge)
	res, err := svc.Evaluate(context.Background(), qiface.QualityRequest{
		RequestID: "judge-1", TenantID: "t1", OriginalPrompt: "请计算订单金额", ModelOutput: "今天天气不错",
	})
	if err != nil {
		t.Fatal(err)
	}
	if judge.calls != 1 || !strings.Contains(judge.input.UserPrompt, "今天天气不错") {
		t.Errorf("judge not invoked with output: calls=%d input=%+v", judge.calls, judge.input)
	}
	if res.JudgeScore == nil || *res.JudgeScore != 10 || res.RuleScore == nil {
		t.Fatalf("scores not exposed: %+v", res)
	}
	if res.Score >= *res.RuleScore {
		t.Errorf("judge failure should lower score: final=%v rule=%v", res.Score, *res.RuleScore)
	}
	if res.FailureCategory != qtypes.CategorySemanticPoor || res.Passed ||
		res.UpgradeDecision != qtypes.DecisionUpgradeNeeded {
		t.Errorf("unexpected decision: %+v", res)
	}
	if res.JudgeCost != 0.0123 || res.JudgeTokens != 1000 || res.JudgeLatencyMs != 42 || res.JudgeModel != "qwen3.5:9b" {
		t.Errorf("judge usage not captured: %+v", res)
	}
	check := findCheck(res, "judge.overall")
	if check == nil || check.Passed || check.Skipped || !strings.Contains(check.Detail, "未回答任务") {
		t.Errorf("judge check missing or wrong: %+v", check)
	}
	if !strings.Contains(strings.Join(res.Details, " "), "judge.overall") {
		t.Errorf("judge detail not persisted in Details: %v", res.Details)
	}
}

func TestJudgeFailureFallsBackToRuleScore(t *testing.T) {
	judge := &fakeJudge{err: errors.New("provider timeout")}
	svc := NewQualityService(nil, 0, judge)
	res, err := svc.Evaluate(context.Background(), qiface.QualityRequest{
		ModelOutput: `{"answer":"ok"}`, OutputFormat: "json", RequiredKeywords: []string{"ok"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.JudgeScore != nil || res.JudgeResult != "unavailable" {
		t.Errorf("failed judge must not report score: %+v", res)
	}
	if res.Score != 100 || !res.Passed || res.RuleScore == nil || *res.RuleScore != 100 {
		t.Errorf("rule fallback broken: %+v", res)
	}
	check := findCheck(res, "judge.overall")
	if check == nil || !check.Skipped || !strings.Contains(check.Detail, "provider timeout") {
		t.Errorf("expected skipped judge check with reason: %+v", check)
	}
}

func TestJudgeInconclusiveDoesNotChangeScore(t *testing.T) {
	judge := &fakeJudge{output: judgeOutput(
		`{"score":95,"result":"inconclusive","reason":"证据不足","evidence":"无"}`)}
	svc := NewQualityService(nil, 0, judge)
	res, err := svc.Evaluate(context.Background(), qiface.QualityRequest{ModelOutput: "简单回答"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Score != *res.RuleScore || !res.Passed {
		t.Errorf("inconclusive must be skipped: %+v", res)
	}
	if res.JudgeResult != "inconclusive" {
		t.Errorf("judge result = %q", res.JudgeResult)
	}
	check := findCheck(res, "judge.overall")
	if check == nil || !check.Skipped {
		t.Errorf("inconclusive check should be skipped: %+v", check)
	}
}

func TestJudgeDisabledOrStructureErrorSkipsCall(t *testing.T) {
	t.Run("per request disable", func(t *testing.T) {
		judge := &fakeJudge{output: judgeOutput(`{"score":0,"result":"fail","reason":"x","evidence":"y"}`)}
		svc := NewQualityService(nil, 0, judge)
		res, err := svc.Evaluate(context.Background(), qiface.QualityRequest{
			ModelOutput: "回答", DisableJudge: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if judge.calls != 0 || res.JudgeScore != nil {
			t.Errorf("judge should not be called: calls=%d res=%+v", judge.calls, res)
		}
	})

	t.Run("empty output", func(t *testing.T) {
		judge := &fakeJudge{output: judgeOutput(`{"score":90,"result":"pass","reason":"x","evidence":"y"}`)}
		svc := NewQualityService(nil, 0, judge)
		res, err := svc.Evaluate(context.Background(), qiface.QualityRequest{ModelOutput: ""})
		if err != nil {
			t.Fatal(err)
		}
		if judge.calls != 0 || res.FailureCategory != qtypes.CategoryStructureError {
			t.Errorf("judge must not run on empty output: calls=%d res=%+v", judge.calls, res)
		}
	})
}
