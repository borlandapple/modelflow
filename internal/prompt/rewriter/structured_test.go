package rewriter

import (
	"context"
	"errors"
	"strings"
	"testing"

	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
)

type fakeExecutor struct {
	result *promptiface.OptimizationResult
	err    error
	params []promptiface.OptimizationParams
}

func (f *fakeExecutor) ExecuteOptimization(_ context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
	f.params = append(f.params, params)
	return f.result, f.err
}

const fiveSectionOutput = `(角色设定)
你是一位精通 Python 异步编程的资深架构师。
(任务目标)
审查代码并重构为高并发版本。
(上下文信息)
alu-spider 项目，需要抓取 5000+ 节点。
(约束条件)
必须使用 aiohttp 和 asyncio，不要修改入库逻辑。
(输出格式)
瓶颈分析 / 重构代码 / 预期收益。`

func TestParseStructuredText(t *testing.T) {
	sections, order, ok := parseStructured(fiveSectionOutput)
	if !ok {
		t.Fatal("parseStructured rejected valid five-section output")
	}
	if len(order) != 5 {
		t.Errorf("order length = %d, want 5", len(order))
	}
	if !strings.Contains(sections[SectionRole], "Python") {
		t.Errorf("role section = %q", sections[SectionRole])
	}
	if !strings.Contains(sections[SectionFormat], "预期收益") {
		t.Errorf("format section = %q", sections[SectionFormat])
	}
}

func TestParseStructuredWithMarkdownHeadingsAndJSON(t *testing.T) {
	withMarkdown := "**" + SectionTask + "**：\n重构代码\n\n### " + SectionRole + "\n架构师\n\n" +
		SectionContext + ":\n高并发场景\n\n" + SectionConstraints + "\n不要改入库逻辑\n"
	sections, _, ok := parseStructured(withMarkdown)
	if !ok {
		t.Fatal("markdown-decorated headings not parsed")
	}
	if sections[SectionTask] != "重构代码" {
		t.Errorf("task = %q", sections[SectionTask])
	}

	jsonOutput := `{"角色设定":"架构师","任务目标":"审查代码","上下文信息":"物流采集","约束条件":["用 aiohttp","不改入库"],"输出格式":"表格"}`
	sections, _, ok = parseStructured(jsonOutput)
	if !ok {
		t.Fatal("JSON output not parsed")
	}
	if !strings.Contains(sections[SectionConstraints], "不改入库") {
		t.Errorf("json constraints = %q", sections[SectionConstraints])
	}
}

func TestParseStructuredRejectsIncomplete(t *testing.T) {
	if _, _, ok := parseStructured("(任务目标)\n只有一段"); ok {
		t.Error("expected incomplete output to be rejected")
	}
}

func TestRewriteUsesLocalModelAndSucceeds(t *testing.T) {
	fake := &fakeExecutor{result: &promptiface.OptimizationResult{
		Content: fiveSectionOutput, ExternalModelID: "qwen3.5:9b",
		InputTokens: 120, OutputTokens: 180, Cost: 0.001,
	}}
	r := New(fake)
	out, err := r.Rewrite(context.Background(), Input{
		RequestID: "req-1", TenantID: "t1", RawPrompt: "帮我看看这段 Python 代码，跑得太慢了",
		SystemContext: "你是助手",
	})
	if err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	if !out.Succeeded {
		t.Fatalf("expected success, got reason %q warnings %v", out.SkipReason, out.Warnings)
	}
	for _, heading := range sectionOrder {
		if !strings.Contains(out.Structured, "("+heading+")") {
			t.Errorf("missing section %s in %q", heading, out.Structured)
		}
	}
	if out.Model != "qwen3.5:9b" || out.Cost != 0.001 {
		t.Errorf("model/cost = %s/%f", out.Model, out.Cost)
	}
	if len(fake.params) != 1 {
		t.Fatalf("executor calls = %d", len(fake.params))
	}
	params := fake.params[0]
	if !params.PreferLocal {
		t.Error("structured rewrite must require a local model")
	}
	if params.Temperature <= 0 || params.Temperature > 0.2 {
		t.Errorf("temperature = %f, want (0, 0.2]", params.Temperature)
	}
	if !strings.Contains(params.SystemPrompt, "(输出格式)") || !strings.Contains(params.UserPrompt, "帮我看看") {
		t.Error("system/user prompt not built correctly")
	}
}

func TestRewriteProtectsCodeBlocks(t *testing.T) {
	code := "```python\nimport asyncio\nprint('alu-spider')\n```"
	modelOutput := `(角色设定)
爬虫架构师
(任务目标)
优化采集性能
(上下文信息)
项目 alu-spider
(约束条件)
保留 [[MF_PROTECTED_0]]
(输出格式)
代码块`
	fake := &fakeExecutor{result: &promptiface.OptimizationResult{Content: modelOutput}}
	out, err := New(fake).Rewrite(context.Background(), Input{RawPrompt: "优化：" + code})
	if err != nil || !out.Succeeded {
		t.Fatalf("Rewrite failed: err=%v out=%+v", err, out)
	}
	if !strings.Contains(out.Structured, code) {
		t.Errorf("original code block lost: %q", out.Structured)
	}
	if strings.Contains(out.Structured, "[[MF_PROTECTED_0]]") {
		t.Error("placeholder leaked into structured prompt")
	}
	if !strings.Contains(fake.params[0].UserPrompt, "[[MF_PROTECTED_0]]") {
		t.Error("model should only see the placeholder, not the code block")
	}
}

func TestRewriteAppendsMissingCodeBlock(t *testing.T) {
	code := "```go\nfunc main() {}\n```"
	fake := &fakeExecutor{result: &promptiface.OptimizationResult{Content: fiveSectionOutput}}
	out, err := New(fake).Rewrite(context.Background(), Input{RawPrompt: "优化：" + code})
	if err != nil || !out.Succeeded {
		t.Fatalf("Rewrite failed: err=%v out=%+v", err, out)
	}
	if !strings.Contains(out.Structured, "(原文代码片段)") || !strings.Contains(out.Structured, code) {
		t.Errorf("missing code block not appended: %q", out.Structured)
	}
	if len(out.Warnings) == 0 {
		t.Error("expected warning about dropped placeholder")
	}
}

func TestRewriteFallsBackOnFailures(t *testing.T) {
	cases := []struct {
		name   string
		fake   *fakeExecutor
		input  Input
		reason string
	}{
		{"model error", &fakeExecutor{err: errors.New("ollama down")}, Input{RawPrompt: "优化代码"}, "model_call_failed"},
		{"nil result", &fakeExecutor{}, Input{RawPrompt: "优化代码"}, "empty_model_result"},
		{"bad output", &fakeExecutor{result: &promptiface.OptimizationResult{Content: "好的，这是你的提示词"}}, Input{RawPrompt: "优化代码"}, "parse_failed"},
		{"empty input", &fakeExecutor{}, Input{RawPrompt: "  "}, "empty_input"},
		{"oversized", &fakeExecutor{}, Input{RawPrompt: strings.Repeat("很长", 7000)}, "input_too_large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := New(tc.fake).Rewrite(context.Background(), tc.input)
			if err != nil {
				t.Fatalf("Rewrite should not return error on fallback: %v", err)
			}
			if out.Succeeded || out.SkipReason != tc.reason {
				t.Errorf("out = %+v, want failure with reason %q", out, tc.reason)
			}
			if out.Structured != "" {
				t.Errorf("fallback should not produce structured text: %q", out.Structured)
			}
		})
	}
}

func TestRewriteNilExecutor(t *testing.T) {
	if _, err := New(nil).Rewrite(context.Background(), Input{RawPrompt: "hello"}); err == nil {
		t.Error("expected error when executor is nil")
	}
}

// 防止模型把改写器自身的保真/格式元规则照抄进"约束条件"段落。
func TestSystemPromptKeepsMetaRulesOutOfSections(t *testing.T) {
	prompt := structuredSystemPrompt()
	for _, required := range []string{
		"绝不可作为内容写进输出段落",
		"严禁把本提示词中的任何规则写进输出",
		"不要照抄本条规则原文",
	} {
		if !strings.Contains(prompt, required) {
			t.Errorf("system prompt missing guard %q", required)
		}
	}
}
