package service

import (
	"context"

	atypes "github.com/modelflow/modelflow/internal/alert/types"
)

// DataSource 是告警评估所需数据的窄接口，由 API 进程注入真实实现。
// 单测可用 fake 替换，无需数据库。
type DataSource interface {
	// Budgets 返回所有租户的预算快照。
	Budgets(ctx context.Context) ([]atypes.BudgetSnapshot, error)
	// Providers 返回 Provider 健康快照。
	Providers() []atypes.ProviderSnapshot
	// CostInWindow 返回某租户在最近 window 分钟内的成本。
	CostInWindow(ctx context.Context, tenantID string, windowMinutes int) (float64, error)
	// CacheHitRatio 返回进程内缓存命中率（0-1）；缓存关闭时返回 (0,false)。
	CacheHitRatio() (float64, bool)
	// RoutingMisjudgeRatio 返回进程内路由误判率（0-1）；无数据时返回 (0,false)。
	RoutingMisjudgeRatio() (float64, bool)
}
