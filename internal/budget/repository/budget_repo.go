// Package repository 提供 Budget 模块的数据访问。
package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/modelflow/modelflow/internal/budget/types"
	"github.com/modelflow/modelflow/internal/database"
)

// BudgetRepo 负责 budget_accounts 的读写。
type BudgetRepo struct {
	db *database.DB
}

// NewBudgetRepo 创建预算账户仓库。
func NewBudgetRepo(db *database.DB) *BudgetRepo {
	return &BudgetRepo{db: db}
}

// GetByTenant 返回租户的预算账户；不存在时返回 (nil, nil)。
func (r *BudgetRepo) GetByTenant(ctx context.Context, tenantID string) (*types.Account, error) {
	const query = `
		SELECT id::text, tenant_id::text, monthly_limit, current_balance, reserved_amount,
		       status, period_start::text, period_end::text, created_at, updated_at
		FROM budget_accounts
		WHERE tenant_id = $1`

	acc := &types.Account{}
	var periodEnd sql.NullString
	err := r.db.QueryRowContext(ctx, query, tenantID).Scan(
		&acc.ID, &acc.TenantID, &acc.MonthlyLimit, &acc.CurrentBalance, &acc.ReservedAmount,
		&acc.Status, &acc.PeriodStart, &periodEnd, &acc.CreatedAt, &acc.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get budget account: %w", err)
	}
	if periodEnd.Valid {
		acc.PeriodEnd = &periodEnd.String
	}
	acc.Available = acc.CurrentBalance - acc.ReservedAmount
	return acc, nil
}

// UpdateLimit 修改预算总额度，并按「已消费金额不变」重算剩余余额。
//
// 已消费 = 旧 monthly_limit − 旧 current_balance。
func (r *BudgetRepo) UpdateLimit(ctx context.Context, tenantID string, limit float64) (*types.Account, error) {
	const query = `
		UPDATE budget_accounts
		SET monthly_limit = $2,
		    current_balance = $2 - (monthly_limit - current_balance),
		    status = CASE WHEN $2 - (monthly_limit - current_balance) > 0 THEN 'active' ELSE 'exhausted' END,
		    updated_at = NOW()
		WHERE tenant_id = $1
		RETURNING id::text, tenant_id::text, monthly_limit, current_balance, reserved_amount,
		          status, period_start::text, period_end::text, created_at, updated_at`

	acc := &types.Account{}
	var periodEnd sql.NullString
	err := r.db.QueryRowContext(ctx, query, tenantID, limit).Scan(
		&acc.ID, &acc.TenantID, &acc.MonthlyLimit, &acc.CurrentBalance, &acc.ReservedAmount,
		&acc.Status, &acc.PeriodStart, &periodEnd, &acc.CreatedAt, &acc.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("update budget limit: %w", err)
	}
	if periodEnd.Valid {
		acc.PeriodEnd = &periodEnd.String
	}
	acc.Available = acc.CurrentBalance - acc.ReservedAmount
	return acc, nil
}
