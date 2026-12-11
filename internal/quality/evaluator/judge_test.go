package evaluator

import (
	"strings"
	"testing"
	"unicode/utf8"

	qiface "github.com/modelflow/modelflow/internal/quality/interface"
)

func TestParseJudgeVerdict(t *testing.T) {
	cases := []struct {
		name       string
		content    string
		wantResult string
		wantScore  float64
		wantErr    bool
	}{
		{
			name:       "plain json pass",
			content:    `{"score":88,"result":"pass","reason":"覆盖全部要求","evidence":"第三段给出了完整步骤"}`,
			wantResult: JudgeResultPass, wantScore: 88,
		},
		{
			name:       "fenced json fail",
			content:    "判定如下：\n```json\n{\"score\":12,\"result\":\"fail\",\"reason\":\"答非所问\",\"evidence\":\"全文只讨论了天气\"}\n```",
			wantResult: JudgeResultFail, wantScore: 12,
		},
		{
			name:       "score only derives verdict",
			content:    `{"score":91,"reason":"结构清晰且覆盖了关键约束"}`,
			wantResult: JudgeResultPass, wantScore: 91,
		},
		{
			name:       "explicit inconclusive skips scoring",
			content:    `{"score":70,"result":"inconclusive","reason":"输出缺少可核对事实","evidence":"无"}`,
			wantResult: JudgeResultInconclusive, wantScore: 70,
		},
		{
			name:       "no reason becomes inconclusive",
			content:    `{"score":99,"result":"pass"}`,
			wantResult: JudgeResultInconclusive, wantScore: 99,
		},
		{
			name:       "score clamped",
			content:    `{"score":150,"result":"pass","reason":"很好","evidence":"见全文"}`,
			wantResult: JudgeResultPass, wantScore: 100,
		},
		{
			name:       "verdict alias and reasons array",
			content:    `{"score":40,"verdict":"FAIL","reasons":["遗漏关键条件","引用不存在"],"evidence":"第二段"}`,
			wantResult: JudgeResultFail, wantScore: 40,
		},
		{name: "malformed", content: "not json at all", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseJudgeVerdict(tc.content)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Result != tc.wantResult || got.Score != tc.wantScore {
				t.Errorf("verdict = %+v, want %s/%.0f", got, tc.wantResult, tc.wantScore)
			}
			if got.Result != JudgeResultInconclusive && got.Reason == "" {
				t.Error("reason must be present for a pass/fail verdict")
			}
		})
	}
}

func TestBuildJudgeUserPromptBoundsAndConstraints(t *testing.T) {
	req := qiface.QualityRequest{
		OriginalPrompt:   strings.Repeat("任务", 5000),
		ModelOutput:      strings.Repeat("输出", 12000),
		OutputFormat:     "json",
		RequiredKeywords: []string{"订单号", "金额"},
	}
	prompt := BuildJudgeUserPrompt(req)
	for _, want := range []string{"<original_task>", "</original_task>", "<model_output>", "output_format: json", "required_keywords: 订单号, 金额", "[truncated]"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	if n := utf8.RuneCountInString(prompt); n > judgePromptRunes+judgeOutputRunes+600 {
		t.Errorf("prompt too long: %d runes", n)
	}
}

func TestJudgeSystemPromptRequiresEvidenceAndInconclusive(t *testing.T) {
	p := JudgeSystemPrompt()
	for _, want := range []string{"inconclusive", "evidence", "JSON"} {
		if !strings.Contains(strings.ToLower(p), strings.ToLower(want)) {
			t.Errorf("system prompt missing %q", want)
		}
	}
}
