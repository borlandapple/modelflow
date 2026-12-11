package context

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// buildHistory 构造一条从 user→assistant 的轮次，Tokens 按 content 长度估算。
func buildHistory(turns int) []MessageEntry {
	out := []MessageEntry{}
	for i := 0; i < turns; i++ {
		out = append(out, MessageEntry{
			Sequence: int64(len(out) + 1),
			Role:     "user",
			Content:  fmt.Sprintf("第%d轮用户的请求：请做一个较长的响应，以便 token 估算更充分。", i+1),
			Tokens:   30,
		})
		out = append(out, MessageEntry{
			Sequence: int64(len(out) + 1),
			Role:     "assistant",
			Content:  fmt.Sprintf("第%d轮助手的长响应：好的，我来帮你，这是详细的回复内容。", i+1),
			Tokens:   40,
		})
	}
	return out
}

// TestPipeline_SkippedWhenBudgetSufficient 预算充足时跳过压缩。
func TestPipeline_SkippedWhenBudgetSufficient(t *testing.T) {
	p := NewPipeline(nil)
	in := PipelineInput{
		RequestID:        "skip-1",
		ContextWindow:    10000, // 大窗口
		MaxOutputTokens:  1000,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "请帮我。",
		History:          buildHistory(3),
	}
	res := p.Run(context.Background(), in)
	if res.Status != StatusSkipped {
		t.Fatalf("预算充足应 skipped，实际 %q Warnings=%v", res.Status, res.Warnings)
	}
	if res.CompressedTokens != res.OriginalTokens {
		t.Fatalf("skip 时压缩 Token 应等于原始")
	}
}

// TestPipeline_SucceededWhenOverBudget 超预算时触发压缩，成功返回。
func TestPipeline_SucceededWhenOverBudget(t *testing.T) {
	policy := DefaultTriggerPolicy()
	policy.MinHistoryTokens = 100 // 降低触发阈值（让短 history 也能触发）
	policy.MinExpectedSavingTokens = 0
	p := NewPipeline(&policy)

	// 故意给个极小窗口让 history 肯定超预算
	turns := 8
	hist := buildHistory(turns)
	in := PipelineInput{
		RequestID:        "compress-1",
		ContextWindow:    800, // 足够小，8 轮 history (560) + 非历史开销(~486) 超窗口
		MaxOutputTokens:  200,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "请帮我做一件事，这件事与历史有关。",
		History:          hist,
	}
	res := p.Run(context.Background(), in)

	if res.OriginalTokens <= 0 {
		t.Fatalf("应计算出原始 Token")
	}
	if res.Status != StatusSucceeded && res.Status != StatusNoBenefit && res.Status != StatusRolledBack {
		t.Fatalf("应 succeeded/no_benefit/rolled_back 之一，实际 %q", res.Status)
	}
	if res.Status == StatusSucceeded && res.CompressedTokens > res.OriginalTokens {
		t.Fatalf("压缩后 Token 不应增加")
	}
}

// TestPipeline_SystemAlwaysPreserved system/developer 必须完整保留。
func TestPipeline_SystemAlwaysPreserved(t *testing.T) {
	policy := DefaultTriggerPolicy()
	policy.MinHistoryTokens = 100
	policy.MinExpectedSavingTokens = 0
	p := NewPipeline(&policy)

	hist := []MessageEntry{
		{Sequence: 1, Role: "system", Content: "必须严格遵守禁止任何越权操作，不得输出敏感信息。", Tokens: 20, Level: LevelP0},
		{Sequence: 2, Role: "assistant", Content: "好的。", Tokens: 5},
	}
	in := PipelineInput{
		RequestID:        "preserve-1",
		ContextWindow:    200,
		MaxOutputTokens:  50,
		SystemPrompt:     "",
		CurrentUserInput: "hello",
		History:          hist,
	}
	res := p.Run(context.Background(), in)

	// 无论压缩/跳过，system 必须在 compressed 里
	found := false
	for _, m := range res.CompressedMsgs {
		if m.Sequence == 1 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("system（P0）消息必须保留，实际 compressed=%d 条", len(res.CompressedMsgs))
	}
}

// TestPipeline_ToolPairPreserved 有 ToolCall 的 assistant → tool 必须成对出现。
func TestPipeline_ToolPairPreserved(t *testing.T) {
	policy := DefaultTriggerPolicy()
	policy.MinHistoryTokens = 100
	policy.MinExpectedSavingTokens = 0
	p := NewPipeline(&policy)

	hist := []MessageEntry{
		{Sequence: 1, Role: "user", Content: "搜索一下天气。", Tokens: 10},
		{Sequence: 2, Role: "assistant", Content: "让我查一下。", Tokens: 10, ToolCall: `{"name":"weather","args":{"city":"bj"}}`},
		{Sequence: 3, Role: "tool", Content: "{\"city\":\"bj\",\"temp\":23}", Tokens: 10},
		{Sequence: 4, Role: "assistant", Content: "北京今天 23 度。", Tokens: 10},
	}
	in := PipelineInput{
		RequestID:        "toolpair-1",
		ContextWindow:    200,
		MaxOutputTokens:  50,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "谢谢。",
		History:          hist,
	}
	res := p.Run(context.Background(), in)

	if res.Status == StatusRolledBack {
		t.Fatalf("合法 ToolPair 不应 rolled_back，reason=%q", res.RollbackReason)
	}
	// 如果 Sequence=2 被保留，Sequence=3 也必须保留
	hasAssistant := false
	hasTool := false
	for _, m := range res.CompressedMsgs {
		switch m.Sequence {
		case 2:
			hasAssistant = true
		case 3:
			hasTool = true
		}
	}
	if hasAssistant && !hasTool {
		t.Fatalf("assistant ToolCall 保留了但对应的 tool Result 被丢弃")
	}
}

// TestPipeline_TriggerTokensNotInflated 压缩后 Token 不得比原始还多（Validate 兜底）。
func TestPipeline_TriggerTokensNotInflated(t *testing.T) {
	policy := DefaultTriggerPolicy()
	policy.MinHistoryTokens = 100
	policy.MinExpectedSavingTokens = 0
	p := NewPipeline(&policy)

	// 让 history 超预算但非常短
	hist := buildHistory(12)
	in := PipelineInput{
		RequestID:        "not-inflate-1",
		ContextWindow:    1000, // 很小，确保触发
		MaxOutputTokens:  100,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "请继续之前的讨论，和 api.go 以及 config.yaml 有关。",
		History:          hist,
	}
	res := p.Run(context.Background(), in)

	if res.CompressedTokens > res.OriginalTokens {
		t.Fatalf("压缩后 Token %d 反而大于原始 %d", res.CompressedTokens, res.OriginalTokens)
	}
}

// TestPipeline_MinExpectedSavingNoBenefit 节省不足阈值时返回 no_benefit。
func TestPipeline_MinExpectedSavingNoBenefit(t *testing.T) {
	policy := DefaultTriggerPolicy()
	policy.MinHistoryTokens = 100
	policy.MinExpectedSavingTokens = 1000 // 非常高的阈值，让任何压缩都看起来没收益
	p := NewPipeline(&policy)

	hist := buildHistory(5)
	in := PipelineInput{
		RequestID:        "no-benefit-1",
		ContextWindow:    500,
		MaxOutputTokens:  100,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "请继续。",
		History:          hist,
	}
	res := p.Run(context.Background(), in)

	// 因为 MinExpectedSavingTokens 极高，几乎肯定会返回 no_benefit 或 skipped
	if res.Status != StatusNoBenefit && res.Status != StatusSkipped {
		t.Fatalf("应 no_benefit 或 skipped，实际 %q", res.Status)
	}
}

// TestSegmenter_RecentWindow 验证 recent 窗口取 Min~Max 轮次。
func TestSegmenter_RecentWindow(t *testing.T) {
	seger := NewDefaultSegmenter(2, 4)

	hist := []MessageEntry{}
	for i := 0; i < 6; i++ {
		hist = append(hist, MessageEntry{Sequence: int64(len(hist) + 1), Role: "user", Content: fmt.Sprintf("u%d", i), Tokens: 5})
		hist = append(hist, MessageEntry{Sequence: int64(len(hist) + 1), Role: "assistant", Content: fmt.Sprintf("a%d", i), Tokens: 5})
	}

	segs := seger.Segment(hist)

	// 最后 4 轮应为 recent（Preserve=true），前面 2 轮应为 task
	var recentCount, taskCount, systemCount int
	for _, s := range segs {
		switch s.Kind {
		case SegmentRecent:
			recentCount++
			if !s.Preserve {
				t.Fatalf("recent 应 Preserve=true")
			}
		case SegmentTask:
			taskCount++
		case SegmentSystem:
			systemCount++
		}
	}
	if systemCount != 0 {
		t.Fatalf("无 system/developer 段")
	}
	if taskCount+recentCount != 6 {
		t.Fatalf("6 轮应切成 6 段（每段一轮），实际 task=%d recent=%d", taskCount, recentCount)
	}
	if strings.Join([]string{fmt.Sprintf("task=%d", taskCount), fmt.Sprintf("recent=%d", recentCount)}, "/") != "task=2/recent=4" {
		t.Fatalf("期望 2 个 task + 4 个 recent，实际 task=%d recent=%d", taskCount, recentCount)
	}
}

// TestImportanceScorer_ConstraintDetected 含约束词的消息应被打分较高。
func TestImportanceScorer_ConstraintDetected(t *testing.T) {
	scorer := NewImportanceScorer("做一件事")
	hist := []MessageEntry{
		{Sequence: 1, Role: "assistant", Content: "好的。", Tokens: 5},
		{Sequence: 2, Role: "assistant", Content: "**必须**遵守规范，**严禁**在生产环境输出调试信息，**不得**越权。", Tokens: 25},
	}
	out := scorer.Score(hist)
	// 约束词命中的那条（index 1）应该分更高
	if out[1].Importance <= out[0].Importance {
		t.Fatalf("含约束词消息分数应高于普通消息，实际 %v / %v", out[1].Importance, out[0].Importance)
	}
}
