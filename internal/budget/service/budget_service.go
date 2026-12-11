// Package service 实现 Budget 预算检查、预留、结算与释放。
package service

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/modelflow/modelflow/internal/budget/repository"
	"github.com/modelflow/modelflow/internal/budget/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// BudgetService 实现 budget/interface.BudgetManager。
type BudgetService struct {
	accounts     *repository.BudgetRepo
	reservations *repository.ReservationRepo
}

// NewBudgetService 创建预算服务。
func NewBudgetService(accounts *repository.BudgetRepo, reservations *repository.ReservationRepo) *BudgetService {
	return &BudgetService{accounts: accounts, reservations: reservations}
}

// Check 调用前检查可用余额是否充足。
// 租户没有预算账户时视为未启用预算控制，直接放行。
func (s *BudgetService) Check(ctx context.Context, tenantID string, estimatedCost float64) error {
	acc, err := s.accounts.GetByTenant(ctx, tenantID)
	if err != nil {
		return err
	}
	if acc == nil {
		return nil
	}
	if acc.Status != "active" {
		return apperrors.New(apperrors.ErrBudgetExceeded,
			fmt.Sprintf("budget account is %s", acc.Status), nil)
	}
	if acc.Available < estimatedCost {
		return apperrors.New(apperrors.ErrBudgetExceeded,
			fmt.Sprintf("insufficient budget: available %.8f, required %.8f", acc.Available, estimatedCost), nil)
	}
	return nil
}

// Reserve 原子预留预算，返回预留记录。
// 余额不足返回 ErrBudgetExceeded；租户未配置预算账户返回 ErrNotFound。
func (s *BudgetService) Reserve(ctx context.Context, tenantID, requestRecordID string, estimatedCost float64) (*types.Reservation, error) {
	if estimatedCost < 0 {
		estimatedCost = 0
	}

	res, err := s.reservations.Reserve(ctx, tenantID, requestRecordID, estimatedCost)
	if err != nil {
		return nil, err
	}
	if res != nil {
		return res, nil
	}

	exists, err := s.reservations.HasAccount(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperrors.New(apperrors.ErrNotFound,
			"budget account not configured for tenant "+tenantID, nil)
	}
	return nil, apperrors.New(apperrors.ErrBudgetExceeded,
		fmt.Sprintf("insufficient budget for reserved amount %.8f", estimatedCost), nil)
}

// Settle 结算预留，扣减实际费用。实际费用超过预留时允许余额出现负值（超支可追溯）。
func (s *BudgetService) Settle(ctx context.Context, reservationID string, actualCost float64) error {
	err := s.reservations.Settle(ctx, reservationID, actualCost)
	if err == sql.ErrNoRows {
		return apperrors.New(apperrors.ErrNotFound, "reservation not found: "+reservationID, nil)
	}
	if err != nil {
		return apperrors.New(apperrors.ErrBudgetConflict, err.Error(), err)
	}
	return nil
}

// Release 释放预留金额（调用失败时使用）。
func (s *BudgetService) Release(ctx context.Context, reservationID string) error {
	err := s.reservations.Release(ctx, reservationID)
	if err == sql.ErrNoRows {
		return apperrors.New(apperrors.ErrNotFound, "reservation not found: "+reservationID, nil)
	}
	if err != nil {
		return apperrors.New(apperrors.ErrBudgetConflict, err.Error(), err)
	}
	return nil
}

// ReapExpired 清理过期未结算预留，返回清理条数（F1-6 兜底定时任务调用）。
func (s *BudgetService) ReapExpired(ctx context.Context) (int64, error) {
	return s.reservations.ReapExpired(ctx)
}

// Get 返回租户预算账户。
func (s *BudgetService) Get(ctx context.Context, tenantID string) (*types.Account, error) {
	return s.accounts.GetByTenant(ctx, tenantID)
}

// UpdateLimit 修改预算上限。
func (s *BudgetService) UpdateLimit(ctx context.Context, tenantID string, limit float64) (*types.Account, error) {
	if limit < 0 {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "monthly_limit must be non-negative", nil)
	}
	acc, err := s.accounts.UpdateLimit(ctx, tenantID, limit)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "budget account not configured for tenant "+tenantID, nil)
	}
	return acc, nil
}
