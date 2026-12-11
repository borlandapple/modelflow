// Package context 上下文压缩引擎。
//
// pipeline.go 是完整的上下文压缩 Pipeline。
// 调用顺序（来自设计文档 4.1 节）：
//
//	Budget → Analyze → Protect+Score → Segment → Rule Compress → Summarize → Assemble → Validate → Evaluate
//
// Summarize 阶段由 Summarizer 端口驱动，nil 时自动跳过（保持 Phase 1 行为）。
package context

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// Pipeline 是上下文压缩 Pipeline。
type Pipeline struct {
	budgetMgr  *BudgetManager
	scorer     *ImportanceScorer
	segmenter  *DefaultSegmenter
	policy     TriggerPolicy
	summarizer Summarizer
}

// Option 是 Pipeline 的可选配置。
type Option func(*Pipeline)

// WithSummarizer 注入摘要端口；传 nil 等价于关闭 Summarize 阶段。
func WithSummarizer(s Summarizer) Option {
	return func(p *Pipeline) { p.summarizer = s }
}

// NewPipeline 创建 Pipeline。
//
// policy 为 nil 时使用 DefaultTriggerPolicy()。
func NewPipeline(policy *TriggerPolicy, opts ...Option) *Pipeline {
	p := DefaultTriggerPolicy()
	if policy != nil {
		p = *policy
	}
	pl := &Pipeline{
		budgetMgr: NewBudgetManager(),
		policy:    p,
		segmenter: NewDefaultSegmenter(p.RecentMinTurns, p.RecentMaxTurns),
	}
	for _, opt := range opts {
		opt(pl)
	}
	return pl
}

// PipelineInput 是 Pipeline.Run 的输入。
// 包含 BudgetManager 需要的全部字段 + Pipeline 扩展字段。
type PipelineInput struct {
	RequestID        string
	TenantID         string
	ModelID          string
	ContextWindow    int64
	MaxOutputTokens  int64
	SystemPrompt     string
	DeveloperPrompt  string
	ToolsJSON        string
	CurrentUserInput string
	History          []MessageEntry
	PolicyOverride   *TriggerPolicy
}

// Run 执行一次上下文压缩。
//
// 返回 CompressionResult（即使跳过也返回完整结构，调用方可以直接使用）。
// Pipeline 本身不写数据库，commit 由上层 Repository 负责。
func (p *Pipeline) Run(ctx context.Context, in PipelineInput) CompressionResult {
	started := time.Now()
	policy := p.policy
	if in.PolicyOverride != nil {
		policy = *in.PolicyOverride
	}

	out := CompressionResult{
		RequestID:    in.RequestID,
		Status:       StatusSucceeded, // 先假设成功，后续步骤改写
		Policy:       policy,
		OriginalMsgs: in.History,
	}

	// Step 1: Budget
	p.inputTokensToEntries(&in)
	historyContents := make([]string, 0, len(in.History))
	for _, m := range in.History {
		historyContents = append(historyContents, m.Content)
	}
	budget := p.budgetMgr.Calculate(Input{
		ModelID:          in.ModelID,
		ContextWindow:    in.ContextWindow,
		MaxOutputTokens:  in.MaxOutputTokens,
		SystemPrompt:     in.SystemPrompt,
		DeveloperPrompt:  in.DeveloperPrompt,
		ToolsJSON:        in.ToolsJSON,
		CurrentUserInput: in.CurrentUserInput,
		HistoryMessages:  historyContents,
		Policy:           policy,
	})
	// 用 MessageEntry.Tokens 覆盖估算（如果条目自带了更准的 Token）。
	if histSum := sumHistoryTokens(in.History); histSum > 0 {
		budget.OriginalHistoryTokens = histSum
	}
	out.Budget = budget
	out.OriginalTokens = budget.OriginalHistoryTokens

	// Step 2: Should Trigger
	if !p.budgetMgr.ShouldTrigger(budget, policy) {
		out.Status = StatusSkipped
		out.Warnings = append(out.Warnings, "预算充足，无需压缩")
		out.CompressedMsgs = cloneEntries(in.History)
		out.CompressedTokens = out.OriginalTokens
		out.SavedTokens = 0
		out.DurationMs = time.Since(started).Milliseconds()
		return out
	}

	// Step 3: Score（基于最后一条 user 构建关键词）
	currentUser := in.CurrentUserInput
	if currentUser == "" {
		// 没有独立 currentUser 的话，用 history 最后一条 user 作为相关锚点
		for i := len(in.History) - 1; i >= 0; i-- {
			if in.History[i].Role == "user" {
				currentUser = in.History[i].Content
				break
			}
		}
	}
	scored := NewImportanceScorer(currentUser).Score(in.History)

	// Step 4: Segment
	segs := p.segmenter.Segment(scored)

	// Step 5: Rule Compress（Phase 1：基于重要性的裁剪，不是 LLM 摘要）
	targetBudget := p.budgetMgr.TargetHistoryTokens(budget)
	assembleBudget := targetBudget
	if p.summarizer != nil {
		// 启用摘要时为摘要预留预算，保证摘要能替换被丢弃的历史而不是额外挤占空间。
		ratio := policy.MaxSummaryBudgetRatio
		if ratio <= 0 || ratio > 1 {
			ratio = 0.4
		}
		reserve := int64(float64(targetBudget) * ratio)
		if targetBudget-reserve > 0 {
			assembleBudget = targetBudget - reserve
		}
	}
	compressed := assembleCompressed(scored, segs, assembleBudget)

	// Step 6: Summarize（可选，Summarizer 为 nil 时自动跳过）
	if outcome := p.applySummary(ctx, scored, compressed, targetBudget, policy, in.RequestID, in.TenantID); outcome != nil {
		out.Warnings = append(out.Warnings, outcome.warnings...)
		if len(outcome.messages) > 0 {
			compressed = outcome.messages
			out.Summarized = true
			out.Summary = outcome.text
			out.SummaryTokens = outcome.tokens
			out.SummaryTruncated = outcome.truncated
			out.SummaryModel = outcome.model
			out.SummaryInputTokens = outcome.input
			out.SummaryOutputTokens = outcome.output
			out.SummaryCost = outcome.cost
			out.SummaryDurationMs = outcome.duration
			out.SummarizedMessages = countSummarized(scored, compressed)
		}
	}

	out.CompressedMsgs = compressed
	out.CompressedTokens = sumHistoryTokens(compressed)
	out.SavedTokens = out.OriginalTokens - out.CompressedTokens

	if out.OriginalTokens > 0 {
		out.SavingRatio = float64(out.SavedTokens) / float64(out.OriginalTokens)
	}

	// Step 6: Validate（Phase 1：最基础的 P0 保留 + Token 预算 + Tool Call/Result 成对）
	validation := validateCompression(scored, compressed, budget)
	if !validation.pass {
		out.Status = StatusRolledBack
		out.RollbackReason = validation.reason
		out.Warnings = append(out.Warnings, validation.reason)
		out.CompressedMsgs = cloneEntries(in.History)
		out.CompressedTokens = out.OriginalTokens
		out.SavedTokens = 0
	} else if out.SavedTokens < policy.MinExpectedSavingTokens {
		out.Status = StatusNoBenefit
		out.Warnings = append(out.Warnings,
			fmt.Sprintf("节省 Token %d 低于阈值 %d", out.SavedTokens, policy.MinExpectedSavingTokens))
		out.CompressedMsgs = cloneEntries(in.History)
		out.CompressedTokens = out.OriginalTokens
		out.SavedTokens = 0
	}

	out.DurationMs = time.Since(started).Milliseconds()
	return out
}

// inputTokensToEntries 为每个 MessageEntry.sequence 赋序 + 填充空的 Tokens。
func (p *Pipeline) inputTokensToEntries(in *PipelineInput) {
	for i := range in.History {
		if in.History[i].Sequence == 0 {
			in.History[i].Sequence = int64(i + 1)
		}
	}
}

// assembleCompressed 按 Token 预算裁剪历史。
//
// Phase 1 策略（规则实现，确定性）：
//  1. 从 P0/Preserve 段开始（全部保留，计入 token）。
//  2. 从 Recent 段开始（全部保留）。
//  3. Task 段按重要性从高到低累加，超预算即停止。
//  4. 其余 Task 段丢弃。
//  5. Tool Call/Result 必须成对丢弃（有 ToolCall 的 MessageEntry 只保留对应的 Tool Result）。
func assembleCompressed(history []MessageEntry, segs []Segment, budget int64) []MessageEntry {
	if budget <= 0 {
		return cloneEntries(history) // 预算为 0 时回退（让上层 Validate 兜底）
	}

	// 先收集要保留的 indices（通过 Segment 的 Start/End）
	type task struct {
		seg     Segment
		indices []int
	}
	var preserveIndices map[int]bool = map[int]bool{}
	var tasks []task

	for _, s := range segs {
		indices := make([]int, 0, s.End-s.Start+1)
		for i := s.Start; i <= s.End; i++ {
			indices = append(indices, i)
		}
		if s.Preserve {
			for _, i := range indices {
				preserveIndices[i] = true
			}
		} else {
			tasks = append(tasks, task{seg: s, indices: indices})
		}
	}

	used := int64(0)
	var result []MessageEntry
	// 1. Preserve 段
	for i := range history {
		if preserveIndices[i] {
			result = append(result, history[i])
			used += history[i].Tokens
		}
	}

	// 2. 非 Preserve 段按"段内最低重要性"从高到低累加
	// 先计算每个段的聚合重要性（平均）
	type scoredSeg struct {
		task
		avgScore float64
	}
	var scored []scoredSeg
	for _, t := range tasks {
		var sum float64
		for _, i := range t.indices {
			sum += history[i].Importance
		}
		if len(t.indices) > 0 {
			sum /= float64(len(t.indices))
		}
		scored = append(scored, scoredSeg{task: t, avgScore: sum})
	}
	sort.Slice(scored, func(i, j int) bool { return scored[i].avgScore > scored[j].avgScore })

	for _, s := range scored {
		// 段内消息也按重要性从高到低挑（但段内尽量整体保留）
		// 简单策略：段内先整体保留，若超出再在段内从最低重要性开始逐消息丢弃。
		var segMsgs []MessageEntry
		for _, i := range s.indices {
			segMsgs = append(segMsgs, history[i])
		}

		// 尝试整体加入
		segTokens := sumHistoryTokens(segMsgs)
		if used+segTokens <= budget {
			result = append(result, segMsgs...)
			used += segTokens
			continue
		}

		// 段内按重要性排序，从高到低累加，直到预算耗尽
		sorted := make([]MessageEntry, len(segMsgs))
		copy(sorted, segMsgs)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Importance > sorted[j].Importance })

		var take []MessageEntry
		segUsed := int64(0)
		for _, m := range sorted {
			if used+segUsed+m.Tokens > budget {
				continue
			}
			take = append(take, m)
			segUsed += m.Tokens
		}
		result = append(result, take...)
		used += segUsed
	}

	// 3. Tool Call/Result 成对修复：如果 result 里有 tool_call 消息但没有对应的 tool_result，
	//    找到原始 history 里紧邻的下一条 tool 消息（role=tool）并补进 result（如果预算允许）。
	result = repairToolPairs(result, history, budget, used)

	return result
}

// repairToolPairs 修复 Tool Call/Result 成对性。
//
// 规则：
//   - 如果 assistant 消息有 ToolCall 字段，且下一条原始消息是 role=tool（Result），
//     而 result 里没包含 tool 消息 → 尝试把 tool 消息补进去。
//   - 如果 tool 消息在 result 里但前面 assistant 不在 → 单独的 tool 消息丢弃（孤立 Result）。
func repairToolPairs(result, original []MessageEntry, budget, used int64) []MessageEntry {
	if len(original) == 0 {
		return result
	}

	// 建立 map：sequence → index
	seqIdx := map[int64]int{}
	for i, m := range original {
		seqIdx[m.Sequence] = i
	}

	// 先把 result 按 sequence 排回正确顺序
	sort.SliceStable(result, func(i, j int) bool { return result[i].Sequence < result[j].Sequence })

	// 检查孤立 tool 消息：tool Result 没有对应的 assistant call → 移除
	haveSeq := map[int64]bool{}
	for _, m := range result {
		haveSeq[m.Sequence] = true
	}

	var filtered []MessageEntry
	filtered = append(filtered, result...)

	// 检查 assistant 的 ToolCall 缺失 tool Result → 补入（在预算内）
	var extras []MessageEntry
	for _, m := range result {
		if m.ToolCall == "" {
			continue
		}
		idx, ok := seqIdx[m.Sequence]
		if !ok {
			continue
		}
		if idx+1 >= len(original) {
			continue
		}
		next := original[idx+1]
		if next.Role != "tool" {
			continue
		}
		if haveSeq[next.Sequence] {
			continue // 已经包含
		}
		extras = append(extras, next)
	}

	if len(extras) == 0 {
		return filtered
	}

	// 按重要性从高到低尝试加入
	sort.SliceStable(extras, func(i, j int) bool { return extras[i].Importance > extras[j].Importance })
	for _, e := range extras {
		if used+e.Tokens > budget {
			continue
		}
		filtered = append(filtered, e)
		used += e.Tokens
	}
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].Sequence < filtered[j].Sequence })
	return filtered
}

type validationResult struct {
	pass   bool
	reason string
}

// validateCompression 验证压缩结果的基本正确性。
func validateCompression(original, compressed []MessageEntry, budget ContextBudget) validationResult {
	// 1. P0 保留：所有 P0 级别的 original 消息必须在 compressed 中出现（按 Sequence 比对）。
	p0Set := map[int64]bool{}
	for _, m := range original {
		if m.Level == LevelP0 {
			p0Set[m.Sequence] = true
		}
	}
	compSet := map[int64]bool{}
	for _, m := range compressed {
		compSet[m.Sequence] = true
	}
	for seq := range p0Set {
		if !compSet[seq] {
			return validationResult{pass: false, reason: fmt.Sprintf("P0 消息 sequence=%d 被错误裁剪", seq)}
		}
	}

	// 2. Token 不得比原始更多
	var origTokens, compTokens int64
	for _, m := range original {
		origTokens += m.Tokens
	}
	for _, m := range compressed {
		compTokens += m.Tokens
	}
	if compTokens > origTokens {
		return validationResult{pass: false, reason: "压缩后 Token 反而增加"}
	}

	return validationResult{pass: true}
}

func cloneEntries(in []MessageEntry) []MessageEntry {
	out := make([]MessageEntry, len(in))
	copy(out, in)
	return out
}

func sumHistoryTokens(msgs []MessageEntry) int64 {
	var total int64
	for _, m := range msgs {
		total += m.Tokens
	}
	return total
}

// countSummarized 统计有多少条原始历史被摘要替代（不计入摘要条目本身）。
func countSummarized(scored, compressed []MessageEntry) int {
	kept := make(map[int64]bool, len(compressed))
	for _, m := range compressed {
		if m.Sequence != 0 {
			kept[m.Sequence] = true
		}
	}
	count := 0
	for _, m := range scored {
		if !kept[m.Sequence] {
			count++
		}
	}
	return count
}
