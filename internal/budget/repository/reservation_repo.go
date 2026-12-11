// Package repository 提供 Budget 模块的数据访问。
package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/modelflow/modelflow/internal/budget/types"
	"github.com/modelflow/modelflow/internal/database"
)

// ReservationRepo 负责 budget_reservations 与预算余额的原子变更。
type ReservationRepo struct {
	db *database.DB
}

// NewReservationRepo 创建预留仓库。
func NewReservationRepo(db *database.DB) *ReservationRepo {
	return &ReservationRepo{db: db}
}

// HasAccount 判断租户是否存在预算账户。
func (r *ReservationRepo) HasAccount(ctx context.Context, tenantID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM budget_accounts WHERE tenant_id = $1)`, tenantID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check budget account: %w", err)
	}
	return exists, nil
}

// Reserve 原子预留预算并创建预留记录。
//
// 并发安全：通过单条 UPDATE 的 WHERE 条件（current_balance - reserved_amount >= 金额）
// 在数据库行锁下完成检查与扣减，等价于乐观锁 + 事务，不会超支。
// 返回 (nil, nil) 表示可用余额不足。
func (r *ReservationRepo) Reserve(ctx context.Context, tenantID, requestRecordID string, amount float64) (*types.Reservation, error) {
	const query = `
		WITH acct AS (
			UPDATE budget_accounts
			SET reserved_amount = reserved_amount + $2,
			    updated_at = NOW()
			WHERE tenant_id = $1
			  AND status = 'active'
			  AND current_balance - reserved_amount >= $2
			RETURNING id
		)
		INSERT INTO budget_reservations
			(budget_account_id, request_record_id, reserved_amount, status, expires_at)
		SELECT acct.id, $3::uuid, $2, 'reserved', NOW() + interval '15 minutes'
		FROM acct
		RETURNING id::text, budget_account_id::text, request_record_id::text,
		          reserved_amount, settled_amount, status, expires_at, created_at`

	res := &types.Reservation{}
	err := r.db.QueryRowContext(ctx, query, tenantID, amount, requestRecordID).Scan(
		&res.ID, &res.BudgetAccountID, &res.RequestID,
		&res.ReservedAmount, &res.SettledAmount, &res.Status, &res.ExpiresAt, &res.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reserve budget: %w", err)
	}
	return res, nil
}

// Settle 结算预留：扣减实际费用、释放剩余预留额度。
//
// 幂等：已结算的预留直接返回成功，重复结算不会二次扣费。
func (r *ReservationRepo) Settle(ctx context.Context, reservationID string, actualCost float64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin settle tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var accountID, status string
	var reserved float64
	err = tx.QueryRowContext(ctx, `
		SELECT budget_account_id::text, reserved_amount, status
		FROM budget_reservations
		WHERE id = $1
		FOR UPDATE`, reservationID).Scan(&accountID, &reserved, &status)
	if err == sql.ErrNoRows {
		return sql.ErrNoRows
	}
	if err != nil {
		return fmt.Errorf("lock reservation: %w", err)
	}

	switch status {
	case types.StatusSettled:
		return nil // 幂等返回
	case types.StatusReserved:
		// 继续结算
	default:
		return fmt.Errorf("reservation %s is %s, cannot settle", reservationID, status)
	}

	if actualCost < 0 {
		actualCost = 0
	}

	const updateAccount = `
		UPDATE budget_accounts
		SET current_balance = current_balance - $2,
		    reserved_amount = GREATEST(reserved_amount - $3, 0),
		    status = CASE WHEN current_balance - $2 <= 0 THEN 'exhausted' ELSE status END,
		    updated_at = NOW()
		WHERE id = $1`
	if _, err := tx.ExecContext(ctx, updateAccount, accountID, actualCost, reserved); err != nil {
		return fmt.Errorf("commit budget amount: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE budget_reservations
		SET settled_amount = $2, status = 'settled'
		WHERE id = $1`, reservationID, actualCost); err != nil {
		return fmt.Errorf("mark reservation settled: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit settle tx: %w", err)
	}
	return nil
}

// Release 释放预留金额（调用失败时使用）。
//
// 幂等：已释放的预留直接返回成功；已结算的预留不再回滚额度。
func (r *ReservationRepo) Release(ctx context.Context, reservationID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin release tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var accountID, status string
	var reserved float64
	err = tx.QueryRowContext(ctx, `
		SELECT budget_account_id::text, reserved_amount, status
		FROM budget_reservations
		WHERE id = $1
		FOR UPDATE`, reservationID).Scan(&accountID, &reserved, &status)
	if err == sql.ErrNoRows {
		return sql.ErrNoRows
	}
	if err != nil {
		return fmt.Errorf("lock reservation: %w", err)
	}

	switch status {
	case types.StatusReleased, types.StatusSettled:
		return nil // 幂等返回
	case types.StatusReserved:
		// 继续释放
	default:
		return fmt.Errorf("reservation %s is %s, cannot release", reservationID, status)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE budget_accounts
		SET reserved_amount = GREATEST(reserved_amount - $2, 0),
		    updated_at = NOW()
		WHERE id = $1`, accountID, reserved); err != nil {
		return fmt.Errorf("release budget amount: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE budget_reservations
		SET status = 'released'
		WHERE id = $1`, reservationID); err != nil {
		return fmt.Errorf("mark reservation released: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit release tx: %w", err)
	}
	return nil
}

// ReapExpired 清理过期未结算的预留（F1-6 兜底）。
//
// 正常断流路径由 ChatService.release 用无取消 ctx 即时释放；本方法处理
// release 本身也失败、补偿任务尚未重试的窗口：把 expires_at 已过且仍为
// 'reserved' 的记录对应的额度归还账户，并把状态标记为 'released'。
// 单条 SQL 在事务内完成，返回清理条数。幂等：重复执行对已 released 行无操作。
func (r *ReservationRepo) ReapExpired(ctx context.Context) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin reap tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 先锁定需要处理的目标行，避免并发 reap 重复归还。
	rows, err := tx.QueryContext(ctx, `
		SELECT id, budget_account_id, reserved_amount
		FROM budget_reservations
		WHERE status = 'reserved' AND expires_at < NOW()
		FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return 0, fmt.Errorf("select expired reservations: %w", err)
	}
	type expiredRow struct {
		id, accountID string
		amount        float64
	}
	var targets []expiredRow
	for rows.Next() {
		var t expiredRow
		if err := rows.Scan(&t.id, &t.accountID, &t.amount); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan expired reservation: %w", err)
		}
		targets = append(targets, t)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close expired rows: %w", err)
	}
	if len(targets) == 0 {
		return 0, tx.Commit()
	}

	for _, t := range targets {
		if _, err := tx.ExecContext(ctx, `
			UPDATE budget_accounts
			SET reserved_amount = GREATEST(reserved_amount - $2, 0), updated_at = NOW()
			WHERE id = $1`, t.accountID, t.amount); err != nil {
			return 0, fmt.Errorf("reap account %s: %w", t.accountID, err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE budget_reservations
			SET status = 'released'
			WHERE id = $1 AND status = 'reserved'`, t.id); err != nil {
			return 0, fmt.Errorf("mark reservation %s released: %w", t.id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit reap tx: %w", err)
	}
	return int64(len(targets)), nil
}
