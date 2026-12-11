package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/budget"
	budgettypes "github.com/modelflow/modelflow/internal/budget/types"
	"github.com/modelflow/modelflow/internal/cost"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/worker"
	whandler "github.com/modelflow/modelflow/internal/worker/handler"
	"github.com/modelflow/modelflow/internal/worker/repository"
	workersvc "github.com/modelflow/modelflow/internal/worker/service"
	"github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

func openTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 10, MaxIdle: 2,
	})
	if err != nil {
		t.Skipf("postgres unavailable, skipping integration test: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestCompensationEndToEnd 验证完整 Saga 闭环：
// 预留预算 → 模拟结算失败写 Outbox → Worker 认领并执行补偿 → 预算账本最终一致。
func TestCompensationEndToEnd(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	tenantID := idgen.New()
	requestRecordID := idgen.New()
	slug := "worker-e2e-" + tenantID[:8]

	// 种子：租户 + 预算账户（budget.New 的 service 依赖 accounts 表）。
	if _, err := db.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, $2, $3)`,
		tenantID, "worker-e2e", slug); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM budget_reservations WHERE request_record_id = $1`, requestRecordID)
		_, _ = db.ExecContext(ctx, `DELETE FROM request_records WHERE id = $1`, requestRecordID)
		_, _ = db.ExecContext(ctx, `DELETE FROM budget_accounts WHERE tenant_id = $1`, tenantID)
		_, _ = db.ExecContext(ctx, `DELETE FROM iam_tenants WHERE id = $1`, tenantID)
	})

	if _, err := db.ExecContext(ctx,
		`INSERT INTO budget_accounts (tenant_id, monthly_limit, current_balance, status)
		 VALUES ($1, 10.0, 10.0, 'active')`, tenantID); err != nil {
		t.Fatalf("seed budget account: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO request_records (id, tenant_id, request_id, status)
		 VALUES ($1, $2, $3, 'succeeded')`, requestRecordID, tenantID, "req-"+requestRecordID[:8]); err != nil {
		t.Fatalf("seed request record: %v", err)
	}

	budgetModule := budget.New(db)
	budgetSvc := budgetModule.Service()
	res, err := budgetSvc.Reserve(ctx, tenantID, requestRecordID, 1.5)
	if err != nil || res == nil || res.ID == "" {
		t.Fatalf("reserve: res=%+v err=%v", res, err)
	}

	// 模拟上层结算失败 → 写 Outbox（与生产 chat_service 失败路径一致）。
	repo := repository.NewQueueRepo(db)
	emitter := worker.NewEmitter(repo)
	idemKey := "e2e-settle-" + res.ID
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM worker_tasks WHERE idempotency_key LIKE $1`, "%"+idemKey+"%")
		_, _ = db.ExecContext(ctx, `DELETE FROM outbox_events WHERE idempotency_key LIKE $1`, idemKey+"%")
	})

	payload := whandler.SettleRetryPayload{ReservationID: res.ID, ActualCost: 0.8}
	if err := emitter.Emit(ctx, &types.CompensationInput{
		TenantID:       tenantID,
		EventType:      types.EventBudgetSettleFailed,
		AggregateType:  "budget_reservation",
		AggregateID:    res.ID,
		IdempotencyKey: idemKey,
		Payload:        map[string]any{"error": "injected settle failure"},
		TaskType:       types.TaskLedgerSettleRetry,
		TaskPayload:    payload,
	}); err != nil {
		t.Fatalf("emit compensation: %v", err)
	}

	// 注册真实补偿 handler 并单次消费。
	costModule := cost.New(db)
	comp := whandler.New(budgetSvc, costModule.Meter())
	workerInst := workersvc.New(repo, workersvc.Config{PollInterval: time.Hour, Concurrency: 1})
	for taskType, h := range comp.Handlers() {
		workerInst.Register(taskType, h)
	}
	tasks, err := repo.Claim(ctx, "e2e-worker", 10, 2*time.Minute)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("claim: len=%d err=%v", len(tasks), err)
	}
	task := tasks[0]
	if task.TaskType != types.TaskLedgerSettleRetry {
		t.Fatalf("unexpected task type: %s", task.TaskType)
	}
	var decoded whandler.SettleRetryPayload
	if err := json.Unmarshal(task.Payload, &decoded); err != nil || decoded.ReservationID != res.ID {
		t.Fatalf("decode payload: %+v err=%v", decoded, err)
	}
	if err := comp.Settle(ctx, task); err != nil {
		t.Fatalf("compensate settle: %v", err)
	}
	if err := repo.Complete(ctx, task, types.Result{Completed: true, Attempts: task.Attempts}); err != nil {
		t.Fatalf("complete: %v", err)
	}

	// 验收：预算预留已结算、余额按实际费用扣减、任务与事件均为终态。
	var status string
	var settled float64
	if err := db.QueryRowContext(ctx,
		`SELECT status, settled_amount FROM budget_reservations WHERE id = $1`, res.ID).Scan(&status, &settled); err != nil {
		t.Fatalf("query reservation: %v", err)
	}
	if status != budgettypes.StatusSettled {
		t.Fatalf("reservation status = %s, want settled", status)
	}
	if settled < 0.79 || settled > 0.81 {
		t.Fatalf("settled_amount = %f, want ~0.8", settled)
	}

	var taskStatus, eventStatus string
	_ = db.QueryRowContext(ctx, `SELECT status FROM worker_tasks WHERE id = $1`, task.ID).Scan(&taskStatus)
	_ = db.QueryRowContext(ctx, `SELECT status FROM outbox_events WHERE id = $1`, task.OutboxEventID).Scan(&eventStatus)
	if taskStatus != types.StatusSucceeded || eventStatus != "processed" {
		t.Fatalf("terminal statuses: task=%s event=%s", taskStatus, eventStatus)
	}

	// 幂等复现：再次执行补偿不应二次扣费（Settle 内部 status='settled' 直接返回）。
	if err := comp.Settle(ctx, task); err != nil {
		t.Fatalf("idempotent settle: %v", err)
	}
	var balance float64
	_ = db.QueryRowContext(ctx, `SELECT current_balance FROM budget_accounts WHERE tenant_id = $1`, tenantID).Scan(&balance)
	if balance < 9.19 || balance > 9.21 {
		t.Fatalf("balance = %f, want ~9.2 (single deduction)", balance)
	}
}
