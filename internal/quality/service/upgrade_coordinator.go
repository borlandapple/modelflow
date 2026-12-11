package service

import (
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

// Decide 将评估结论映射为三态升级决策（TASK-P08-005/006 表格）。
// 纯函数——候选的实际重执行由 Application（ChatService）编排，Quality 不调用 Router/Provider。
func Decide(passed bool, category qtypes.FailureCategory) qtypes.UpgradeDecision {
	if passed && category == qtypes.CategoryNone {
		return qtypes.DecisionContinue
	}
	if qtypes.CategoryUpgradable(category) {
		return qtypes.DecisionUpgradeNeeded
	}
	return qtypes.DecisionAcceptWithWarn
}
