package context

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// summarizePolicy 返回适合触发摘要的测试策略（小窗口 + 只保留 2 轮 recent）。
func summarizePolicy() TriggerPolicy {
	p := DefaultTriggerPolicy()
	p.MinHistoryTokens = 100
	p.MinExpectedSavingTokens = 0
	p.RecentMinTurns = 2
	p.RecentMaxTurns = 2
	return p
}

// summarizeInput 构造 8 轮（16 条）历史的压缩输入。
func summarizeInput() PipelineInput {
	return PipelineInput{
		RequestID:        "summarize-1",
		ContextWindow:    800,
		MaxOutputTokens:  200,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "请帮我做一件事，这件事与历史有关。",
		History:          buildHistory(8),
	}
}

func TestPipeline_SummarizeDisabled(t *testing.T) {
	p := summarizePolicy()
	pipeline := NewPipeline(&p) // 未注入 Summarizer

	res := pipeline.Run(context.Background(), summarizeInput())
	if res.Summarized {
		t.Fatalf("未注入 Summarizer 时不应执行摘要")
	}
	if res.Summary != "" {
		t.Fatalf("不应产生摘要内容")
	}
}

func TestPipeline_SummarizeSuccess(t *testing.T) {
	p := summarizePolicy()
	var captured SummarizeRequest
	sum := SummarizerFunc(func(ctx context.Context, req SummarizeRequest) (*SummarizeResult, error) {
		captured = req
		return &SummarizeResult{
			Summary:      "用户目标：完成发布相关任务；已确认版本 v1.8.2，涉及 3 个服务，预算 ¥9,800.00。",
			InputTokens:  120,
			OutputTokens: 40,
			Cost:         0.002,
			Model:        "mock-summarizer",
			LatencyMs:    15,
		}, nil
	})

	pipeline := NewPipeline(&p, WithSummarizer(sum))
	res := pipeline.Run(context.Background(), summarizeInput())

	if !res.Summarized {
		t.Fatalf("应执行摘要，warnings=%v", res.Warnings)
	}
	if res.Summary == "" || !strings.Contains(res.Summary, "v1.8.2") {
		t.Fatalf("摘要内容缺失关键事实：%q", res.Summary)
	}
	if res.SummaryModel != "mock-summarizer" {
		t.Fatalf("摘要模型记录错误：%q", res.SummaryModel)
	}
	if res.SummaryInputTokens != 120 || res.SummaryOutputTokens != 40 {
		t.Fatalf("摘要 Token 记录错误：in=%d out=%d", res.SummaryInputTokens, res.SummaryOutputTokens)
	}
	if res.SummaryCost != 0.002 || res.SummaryDurationMs != 15 {
		t.Fatalf("摘要成本/耗时记录错误：cost=%v duration=%d", res.SummaryCost, res.SummaryDurationMs)
	}
	if res.SummaryTokens <= 0 {
		t.Fatalf("摘要 Token 应为正数")
	}
	if res.SummarizedMessages <= 0 {
		t.Fatalf("应记录被替代的消息数")
	}
	if captured.TargetTokens <= 0 {
		t.Fatalf("摘要请求应携带目标 Token 预算")
	}
	if len(captured.Messages) != res.SummarizedMessages {
		t.Fatalf("摘要输入消息数 %d 与被替代消息数 %d 不一致", len(captured.Messages), res.SummarizedMessages)
	}

	// 摘要条目必须插在压缩结果中，且为 system 角色。
	found := false
	for _, m := range res.CompressedMsgs {
		if m.Sequence == 0 && strings.Contains(m.Content, "【历史对话摘要】") {
			found = true
			if m.Role != "system" {
				t.Fatalf("摘要条目角色应为 system，实际 %q", m.Role)
			}
		}
	}
	if !found {
		t.Fatalf("压缩结果中缺少摘要条目")
	}

	if res.CompressedTokens > res.Budget.AvailableHistoryTokens {
		t.Fatalf("压缩后 Token %d 超出可用预算 %d", res.CompressedTokens, res.Budget.AvailableHistoryTokens)
	}
	if res.SavedTokens <= 0 {
		t.Fatalf("压缩后应节省 Token，实际 %d", res.SavedTokens)
	}
	if res.Status != StatusSucceeded {
		t.Fatalf("应 succeeded，实际 %q", res.Status)
	}
}

func TestPipeline_SummarizeFailureFallsBack(t *testing.T) {
	p := summarizePolicy()
	sum := SummarizerFunc(func(ctx context.Context, req SummarizeRequest) (*SummarizeResult, error) {
		return nil, errors.New("provider timeout")
	})

	pipeline := NewPipeline(&p, WithSummarizer(sum))
	res := pipeline.Run(context.Background(), summarizeInput())

	if res.Summarized {
		t.Fatalf("摘要失败时不应标记为已摘要")
	}
	if res.Status != StatusSucceeded {
		t.Fatalf("摘要失败不应影响规则压缩结果，实际 %q reason=%q", res.Status, res.RollbackReason)
	}
	if len(res.CompressedMsgs) == 0 {
		t.Fatalf("应保留规则压缩结果")
	}
	if !containsSubstring(res.Warnings, "智能摘要调用失败") {
		t.Fatalf("应记录摘要失败告警，实际 %v", res.Warnings)
	}
}

func TestPipeline_SummarizeEmptyFallsBack(t *testing.T) {
	p := summarizePolicy()
	sum := SummarizerFunc(func(ctx context.Context, req SummarizeRequest) (*SummarizeResult, error) {
		return &SummarizeResult{Summary: "   "}, nil
	})

	pipeline := NewPipeline(&p, WithSummarizer(sum))
	res := pipeline.Run(context.Background(), summarizeInput())

	if res.Summarized {
		t.Fatalf("空摘要不应被采纳")
	}
	if !containsSubstring(res.Warnings, "智能摘要内容为空") {
		t.Fatalf("应记录空摘要告警，实际 %v", res.Warnings)
	}
}

func TestPipeline_SummarizeTruncated(t *testing.T) {
	p := summarizePolicy()
	longText := strings.Repeat("这是一段非常冗长的历史摘要内容。", 300)
	sum := SummarizerFunc(func(ctx context.Context, req SummarizeRequest) (*SummarizeResult, error) {
		return &SummarizeResult{Summary: longText}, nil
	})

	pipeline := NewPipeline(&p, WithSummarizer(sum))
	res := pipeline.Run(context.Background(), summarizeInput())

	if !res.Summarized {
		t.Fatalf("超长摘要应被截断后采纳，warnings=%v", res.Warnings)
	}
	if !res.SummaryTruncated {
		t.Fatalf("应标记摘要被截断")
	}
	if res.SummaryTokens > res.Budget.AvailableHistoryTokens {
		t.Fatalf("截断后摘要 Token %d 仍超出可用预算 %d", res.SummaryTokens, res.Budget.AvailableHistoryTokens)
	}
	if res.CompressedTokens > res.Budget.AvailableHistoryTokens {
		t.Fatalf("截断后总 Token %d 超出可用预算 %d", res.CompressedTokens, res.Budget.AvailableHistoryTokens)
	}
}

func TestBuildSummarizePrompt(t *testing.T) {
	req := SummarizeRequest{
		TargetTokens: 300,
		Mode:         "conservative",
		Messages: []MessageEntry{
			{Sequence: 1, Role: "user", Content: "版本 v1.8.2，预算 ¥9,800.00"},
			{Sequence: 2, Role: "assistant", Content: "已确认", ToolCall: `{"name":"deploy"}`},
		},
	}
	system, user := BuildSummarizePrompt(req)

	if !strings.Contains(system, "JSON") {
		t.Fatalf("System Prompt 应要求 JSON 输出：%s", system)
	}
	if !strings.Contains(system, "不得推断") {
		t.Fatalf("System Prompt 应包含防推断约束")
	}
	if !strings.Contains(system, "conservative") {
		t.Fatalf("System Prompt 应包含模式说明")
	}
	if !strings.Contains(user, "v1.8.2") || !strings.Contains(user, "tool_call=") {
		t.Fatalf("User Prompt 应包含历史内容与 tool_call 标记：%s", user)
	}
}

func TestParseSummaryContent(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"json", `{"summary":"摘要A"}`, "摘要A"},
		{"code_fence_json", "```json\n{\"summary\":\"摘要B\"}\n```", "摘要B"},
		{"raw_text", "直接文本摘要", "直接文本摘要"},
		{"empty", "   ", ""},
		{"json_empty", `{"summary":""}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseSummaryContent(tc.raw); got != tc.want {
				t.Fatalf("ParseSummaryContent(%q)=%q，期望 %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestPipeline_SummarizeOnlyDroppedMessages(t *testing.T) {
	p := summarizePolicy()
	var captured SummarizeRequest
	sum := SummarizerFunc(func(ctx context.Context, req SummarizeRequest) (*SummarizeResult, error) {
		captured = req
		return &SummarizeResult{Summary: fmt.Sprintf("历史共 %d 条消息，用户目标与已确认结论均已保留，涉及版本与预算等关键事实。", len(req.Messages))}, nil
	})

	pipeline := NewPipeline(&p, WithSummarizer(sum))
	res := pipeline.Run(context.Background(), summarizeInput())

	if !res.Summarized {
		t.Fatalf("应执行摘要，warnings=%v", res.Warnings)
	}
	// 被送去摘要的消息必须全部是被丢弃的消息（压缩结果中不存在）。
	kept := map[int64]bool{}
	for _, m := range res.CompressedMsgs {
		if m.Sequence != 0 {
			kept[m.Sequence] = true
		}
	}
	for _, m := range captured.Messages {
		if kept[m.Sequence] {
			t.Fatalf("保留的消息 sequence=%d 不应被送去摘要", m.Sequence)
		}
	}
}

func containsSubstring(items []string, sub string) bool {
	for _, s := range items {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
