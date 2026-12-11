// Package context 上下文压缩引擎。
//
// 本文件实现 Token 预算管理器。
package context

import (
	"github.com/modelflow/modelflow/pkg/tokenizer"
)

// BudgetManager 是上下文 Token 预算管理器（Phase 1 基础实现）。
//
// 职责：
//   - 接收 Prompt 各部分（system/developer/tools/current/history），计算可用历史预算。
//   - 判断是否达到压缩触发阈值。
//   - 计算历史压缩的目标 Token 量。
//
// 不负责：
//   - 不执行实际压缩（压缩由后续 Compressor 组件完成）。
//   - 不调用任何 Provider。
//   - 不写数据库。
type BudgetManager struct{}

// NewBudgetManager 创建预算管理器。
func NewBudgetManager() *BudgetManager { return &BudgetManager{} }

// Input 是预算计算的输入。
type Input struct {
	ModelID          string
	ContextWindow    int64
	MaxOutputTokens  int64
	SystemPrompt     string
	DeveloperPrompt  string
	ToolsJSON        string
	CurrentUserInput string
	HistoryMessages  []string
	Policy           TriggerPolicy
}

// Calculate 计算上下文 Token 预算。
//
// 安全余量 = max(MinSafetyMarginTokens, ContextWindow * SafetyMarginRatio)。
// 预留输出 = max(MaxOutputTokens / 2, ContextWindow * 0.05)，避免输出预算被挤没。
func (m *BudgetManager) Calculate(in Input) ContextBudget {
	p := in.Policy
	if p.MaxContextUsageRatio <= 0 {
		p = DefaultTriggerPolicy()
	}

	systemTokens := int64(tokenizer.EstimateText(in.SystemPrompt))
	developerTokens := int64(tokenizer.EstimateText(in.DeveloperPrompt))
	toolTokens := int64(tokenizer.EstimateText(in.ToolsJSON))
	currentTokens := int64(tokenizer.EstimateText(in.CurrentUserInput))

	var historyTokens int64
	for _, h := range in.HistoryMessages {
		historyTokens += int64(tokenizer.EstimateText(h))
	}

	safetyMargin := p.MinSafetyMarginTokens
	if safetyMargin == 0 {
		safetyMargin = 256
	}
	if float64(in.ContextWindow)*p.SafetyMarginRatio > float64(safetyMargin) {
		safetyMargin = int64(float64(in.ContextWindow) * p.SafetyMarginRatio)
	}

	reservedOutput := in.MaxOutputTokens
	if reservedOutput <= 0 {
		reservedOutput = int64(float64(in.ContextWindow) * 0.05)
	}

	used := systemTokens + developerTokens + toolTokens + currentTokens + reservedOutput + safetyMargin
	available := in.ContextWindow - used
	if available < 0 {
		available = 0
	}

	return ContextBudget{
		ModelID:                in.ModelID,
		ContextWindow:          in.ContextWindow,
		SystemTokens:           systemTokens,
		DeveloperTokens:        developerTokens,
		CurrentRequestTokens:   currentTokens,
		ToolDefinitionTokens:   toolTokens,
		ReservedOutputTokens:   reservedOutput,
		SafetyMarginTokens:     safetyMargin,
		AvailableHistoryTokens: available,
		OriginalHistoryTokens:  historyTokens,
		Estimated:              true,
	}
}

// TargetHistoryTokens 是压缩后历史的目标 Token 数。
//
// 当 history <= available：直接返回 history（不需要压缩）。
// 否则：返回 available * 0.85（略低于可用预算，给后续调用留缓冲）。
func (m *BudgetManager) TargetHistoryTokens(b ContextBudget) int64 {
	if b.OriginalHistoryTokens <= b.AvailableHistoryTokens {
		return b.OriginalHistoryTokens
	}
	target := int64(float64(b.AvailableHistoryTokens) * 0.85)
	if target <= 0 {
		target = 1
	}
	return target
}

// ShouldTrigger 返回是否应该触发上下文压缩评估。
//
// 触发条件（全部满足才触发）：
//  1. history > available（预算不够）
//  2. history >= MinHistoryTokens（足够长才值得压缩）
//  3. 预计可节省量 >= MinExpectedSavingTokens（预期有收益）
func (m *BudgetManager) ShouldTrigger(b ContextBudget, p TriggerPolicy) bool {
	if p.MinHistoryTokens <= 0 {
		p = DefaultTriggerPolicy()
	}
	if b.OriginalHistoryTokens <= b.AvailableHistoryTokens {
		return false
	}
	if b.OriginalHistoryTokens < p.MinHistoryTokens {
		return false
	}
	shortfall := b.HistoryShortfall()
	if shortfall < p.MinExpectedSavingTokens {
		return false
	}
	return true
}
