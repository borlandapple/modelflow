// Package iface 定义 Budget 模块对外暴露的接口。
package iface

import (
	"context"

	"github.com/modelflow/modelflow/internal/budget/types"
)

// BudgetManager 是预算管理接口：检查 → 预留 → 结算/释放。
type BudgetManager interface {
	// Check 调用前检查余额是否充足。
	Check(ctx context.Context, tenantID string, estimatedCost float64) error

	// Reserve 调用开始时原子预留，返回预留记录。
	Reserve(ctx context.Context, tenantID, requestRecordID string, estimatedCost float64) (*types.Reservation, error)

	// Settle 调用成功后按实际费用结算预留。
	Settle(ctx context.Context, reservationID string, actualCost float64) error

	// Release 调用失败后释放预留金额。
	Release(ctx context.Context, reservationID string) error
}
