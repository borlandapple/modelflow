// Package handler 实现 Worker 的补偿任务处理器：账本结算/记录重试、预算释放重试。
package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	budgetiface "github.com/modelflow/modelflow/internal/budget/interface"
	costiface "github.com/modelflow/modelflow/internal/cost/interface"
	costtypes "github.com/modelflow/modelflow/internal/cost/types"
	"github.com/modelflow/modelflow/internal/worker/types"
)

// SettleRetryPayload 对应 ledger_settle_retry 任务。
type SettleRetryPayload struct {
	ReservationID string  `json:"reservation_id"`
	ActualCost    float64 `json:"actual_cost"`
}

// RecordRetryPayload 对应 ledger_record_retry 任务。
type RecordRetryPayload struct {
	Usage *costtypes.UsageInput `json:"usage"`
}

// ReleaseRetryPayload 对应 budget_release_retry 任务。
type ReleaseRetryPayload struct {
	ReservationID string `json:"reservation_id"`
}

// Compensation 持有补偿所需的业务接口。
type Compensation struct {
	budget budgetiface.BudgetManager
	meter  costiface.CostMeter
}

// New 创建补偿处理器集合。
func New(budget budgetiface.BudgetManager, meter costiface.CostMeter) *Compensation {
	return &Compensation{budget: budget, meter: meter}
}

// Handlers 返回任务类型 → 处理器的映射，供 Worker.Register 注册。
func (c *Compensation) Handlers() map[string]types.Handler {
	return map[string]types.Handler{
		types.TaskLedgerSettleRetry:  c.Settle,
		types.TaskLedgerRecordRetry:  c.RecordUsage,
		types.TaskBudgetReleaseRetry: c.Release,
	}
}

// Settle 重试预算结算。budget_reservations 的 Settle 本身幂等
// （status='settled' 直接返回），补偿重入不会二次扣费。
func (c *Compensation) Settle(ctx context.Context, task *types.Task) error {
	if c.budget == nil {
		return fmt.Errorf("budget manager unavailable")
	}
	var p SettleRetryPayload
	if err := json.Unmarshal(task.Payload, &p); err != nil {
		return fmt.Errorf("decode settle payload: %w", err)
	}
	if p.ReservationID == "" {
		return fmt.Errorf("settle payload missing reservation_id")
	}
	if err := c.budget.Settle(ctx, p.ReservationID, p.ActualCost); err != nil {
		return fmt.Errorf("settle reservation %s: %w", p.ReservationID, err)
	}
	slog.Info("compensation settle succeeded", "reservation_id", p.ReservationID, "task_id", task.ID)
	return nil
}

// RecordUsage 重试账本写入。usage_ledger 对 call_record_id 有唯一约束，
// 重复消费由数据库幂等兜底（Insert 返回 nil 记录视为已存在）。
func (c *Compensation) RecordUsage(ctx context.Context, task *types.Task) error {
	if c.meter == nil {
		return fmt.Errorf("cost meter unavailable")
	}
	var p RecordRetryPayload
	if err := json.Unmarshal(task.Payload, &p); err != nil {
		return fmt.Errorf("decode record payload: %w", err)
	}
	if p.Usage == nil || p.Usage.CallRecordID == "" || p.Usage.ModelID == "" {
		return fmt.Errorf("record payload missing required usage fields")
	}
	if _, err := c.meter.Record(ctx, p.Usage); err != nil {
		return fmt.Errorf("record usage for call %s: %w", p.Usage.CallRecordID, err)
	}
	slog.Info("compensation usage record succeeded", "call_record_id", p.Usage.CallRecordID, "task_id", task.ID)
	return nil
}

// Release 重试预算释放。Release 本身幂等（status='released'/'settled' 直接返回）。
func (c *Compensation) Release(ctx context.Context, task *types.Task) error {
	if c.budget == nil {
		return fmt.Errorf("budget manager unavailable")
	}
	var p ReleaseRetryPayload
	if err := json.Unmarshal(task.Payload, &p); err != nil {
		return fmt.Errorf("decode release payload: %w", err)
	}
	if p.ReservationID == "" {
		return fmt.Errorf("release payload missing reservation_id")
	}
	if err := c.budget.Release(ctx, p.ReservationID); err != nil {
		return fmt.Errorf("release reservation %s: %w", p.ReservationID, err)
	}
	slog.Info("compensation release succeeded", "reservation_id", p.ReservationID, "task_id", task.ID)
	return nil
}
