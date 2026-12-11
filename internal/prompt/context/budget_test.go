package context

import (
	"testing"
)

func TestBudgetManager_SufficientHistory(t *testing.T) {
	mgr := NewBudgetManager()
	budget := mgr.Calculate(Input{
		ModelID:          "mock",
		ContextWindow:    8000,
		MaxOutputTokens:  2000,
		SystemPrompt:     "你是助手。",
		DeveloperPrompt:  "",
		ToolsJSON:        "[]",
		CurrentUserInput: "hello",
		HistoryMessages:  []string{"past message 1", "past message 2"},
		Policy:           DefaultTriggerPolicy(),
	})

	if budget.OriginalHistoryTokens <= 0 {
		t.Fatalf("应计算出历史 Token，实际 %d", budget.OriginalHistoryTokens)
	}
	if mgr.ShouldTrigger(budget, DefaultTriggerPolicy()) {
		t.Fatalf("历史在预算内，不应触发压缩")
	}
	// 预算充足时使用率低，NeedsCompression 应返回 false。
	if budget.NeedsCompression(DefaultTriggerPolicy()) {
		t.Fatalf("历史使用率低时不应 NeedsCompression")
	}
}

func TestBudgetManager_InsufficientHistoryTriggers(t *testing.T) {
	mgr := NewBudgetManager()
	// 构造一个大历史 + 小窗口，确保使用率 > 75% 且 shortfall > 500
	longHistory := ""
	for i := 0; i < 2000; i++ {
		longHistory += "hello world this is a long history message to fill up tokens quickly "
	}
	budget := mgr.Calculate(Input{
		ModelID:          "mock",
		ContextWindow:    4000, // 故意给个小窗口
		MaxOutputTokens:  500,
		SystemPrompt:     "你是助手。",
		CurrentUserInput: "当前请求",
		HistoryMessages:  []string{longHistory},
		Policy:           DefaultTriggerPolicy(),
	})

	if mgr.ShouldTrigger(budget, DefaultTriggerPolicy()) {
		// ShouldTrigger 应该返回 true
	} else {
		t.Fatalf("大历史应触发压缩评估，Shortfall=%d History=%d Available=%d",
			budget.HistoryShortfall(), budget.OriginalHistoryTokens, budget.AvailableHistoryTokens)
	}

	target := mgr.TargetHistoryTokens(budget)
	if target <= 0 {
		t.Fatalf("target history tokens 应为正数")
	}
	if target >= budget.OriginalHistoryTokens {
		t.Fatalf("target 应小于 original history tokens（需要压缩）")
	}
}

func TestBudgetManager_SafetyMargin(t *testing.T) {
	mgr := NewBudgetManager()
	p := DefaultTriggerPolicy()
	// MinSafetyMarginTokens 256 + SafetyMarginRatio 0.05 → 窗口 4000 的安全余量应取 200（0.05*4000）还是 256？
	// 代码里 max(256, 0.05*4000) = max(256, 200) = 256
	budget := mgr.Calculate(Input{
		ContextWindow: 4000,
		Policy:        p,
	})
	if budget.SafetyMarginTokens != 256 {
		t.Fatalf("SafetyMarginTokens 应为 256，实际 %d", budget.SafetyMarginTokens)
	}
}

func TestBudgetManager_ZeroWindow(t *testing.T) {
	mgr := NewBudgetManager()
	budget := mgr.Calculate(Input{
		ContextWindow: 0,
		Policy:        DefaultTriggerPolicy(),
	})
	if budget.AvailableHistoryTokens != 0 {
		t.Fatalf("零窗口下 AvailableHistoryTokens 应为 0")
	}
}

func TestBudgetManager_BelowMinHistoryThreshold(t *testing.T) {
	mgr := NewBudgetManager()
	p := DefaultTriggerPolicy()
	p.MinHistoryTokens = 2000
	// 历史只有 100 Token，不够触发智能摘要
	budget := mgr.Calculate(Input{
		ContextWindow:   4000,
		HistoryMessages: []string{"short"},
		Policy:          p,
	})
	if mgr.ShouldTrigger(budget, p) {
		t.Fatalf("历史 Token 不足 MinHistoryTokens 时不应触发")
	}
}
