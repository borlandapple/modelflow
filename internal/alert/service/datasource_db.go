package service

import (
	"context"
	"time"

	atypes "github.com/modelflow/modelflow/internal/alert/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/observability/metrics"
	ptypes "github.com/modelflow/modelflow/internal/provider/types"
)

// DBDataSource 是 DataSource 的 API 进程实现：预算与成本直接查 DB，
// Provider 快照由 manager 注入，缓存/误判率读进程内 metrics。
type DBDataSource struct {
	db        *database.DB
	providers func() []ptypes.ProviderStatusSnapshot
}

func NewDBDataSource(db *database.DB, providers func() []ptypes.ProviderStatusSnapshot) *DBDataSource {
	return &DBDataSource{db: db, providers: providers}
}

func (d *DBDataSource) Budgets(ctx context.Context) ([]atypes.BudgetSnapshot, error) {
	rows, err := d.db.QueryContext(ctx, `
		SELECT tenant_id::text, monthly_limit, current_balance, status
		FROM budget_accounts WHERE status = 'active'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []atypes.BudgetSnapshot
	for rows.Next() {
		var b atypes.BudgetSnapshot
		var status string
		if err := rows.Scan(&b.TenantID, &b.MonthlyLimit, &b.CurrentBalance, &status); err != nil {
			return nil, err
		}
		b.Used = b.MonthlyLimit - b.CurrentBalance
		b.Status = status
		out = append(out, b)
	}
	return out, rows.Err()
}

func (d *DBDataSource) Providers() []atypes.ProviderSnapshot {
	if d.providers == nil {
		return nil
	}
	snaps := d.providers()
	out := make([]atypes.ProviderSnapshot, 0, len(snaps))
	for _, p := range snaps {
		out = append(out, atypes.ProviderSnapshot{
			ProviderID:          p.ProviderID,
			ProviderName:        p.ProviderName,
			Health:              string(p.Health),
			Circuit:             p.Circuit.String(),
			ConsecutiveFailures: p.ConsecutiveFailures,
		})
	}
	return out
}

func (d *DBDataSource) CostInWindow(ctx context.Context, tenantID string, windowMinutes int) (float64, error) {
	if windowMinutes <= 0 {
		windowMinutes = 60
	}
	from := time.Now().Add(-time.Duration(windowMinutes) * time.Minute)
	var cost float64
	err := d.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_cost), 0) FROM usage_ledger
		WHERE tenant_id = $1::uuid AND recorded_at >= $2`, tenantID, from).Scan(&cost)
	return cost, err
}

func (d *DBDataSource) CacheHitRatio() (float64, bool) {
	hits := metrics.CounterValue(metrics.ResponseCacheHitsTotal, "completion") +
		metrics.CounterValue(metrics.ResponseCacheHitsTotal, "stream")
	misses := metrics.CounterValue(metrics.ResponseCacheMissesTotal, "completion") +
		metrics.CounterValue(metrics.ResponseCacheMissesTotal, "stream")
	total := hits + misses
	if total <= 0 {
		return 0, false
	}
	return hits / total, true
}

func (d *DBDataSource) RoutingMisjudgeRatio() (float64, bool) {
	// model_switch / request_retry 计入误判；manual_review 只是标注。
	var misjudged, total float64
	for _, level := range []string{"trivial", "simple", "medium", "complex"} {
		for _, typ := range []string{"model_switch", "request_retry"} {
			misjudged += metrics.CounterValue(metrics.RoutingCorrectionsTotal, level, typ)
		}
	}
	total = metrics.CounterValue(metrics.RoutingDecisionsTotal, "trivial", "selected") +
		metrics.CounterValue(metrics.RoutingDecisionsTotal, "simple", "selected") +
		metrics.CounterValue(metrics.RoutingDecisionsTotal, "medium", "selected") +
		metrics.CounterValue(metrics.RoutingDecisionsTotal, "complex", "selected")
	if total <= 0 {
		return 0, false
	}
	return misjudged / total, true
}
