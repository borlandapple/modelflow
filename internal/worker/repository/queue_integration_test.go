package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/worker/repository"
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

func uniqueKey(prefix string) string {
	return prefix + "-" + idgen.New()
}

func cleanupTasks(t *testing.T, db *database.DB, key string) {
	t.Helper()
	ctx := context.Background()
	_, _ = db.ExecContext(ctx, `DELETE FROM worker_tasks WHERE idempotency_key LIKE $1`, key+"%")
	_, _ = db.ExecContext(ctx, `DELETE FROM outbox_events WHERE idempotency_key LIKE $1`, key+"%")
}

// TestEmitIdempotent 验证相同幂等键重复 Emit 只落一条事件与一条任务。
func TestEmitIdempotent(t *testing.T) {
	db := openTestDB(t)
	repo := repository.NewQueueRepo(db)
	ctx := context.Background()
	key := uniqueKey("emit-idem")
	t.Cleanup(func() { cleanupTasks(t, db, key) })

	event := &repository.EventInput{
		EventType: types.EventBudgetSettleFailed, AggregateType: "budget_reservation",
		AggregateID: "res-1", IdempotencyKey: key,
		Payload: map[string]any{"actual_cost": 0.12},
	}
	task := &repository.TaskInput{
		TaskType: types.TaskLedgerSettleRetry, IdempotencyKey: key,
		Payload: map[string]any{"reservation_id": "res-1", "actual_cost": 0.12},
	}

	first, err := repo.Emit(ctx, event, task)
	if err != nil || !first {
		t.Fatalf("first emit: inserted=%v err=%v", first, err)
	}
	second, err := repo.Emit(ctx, event, task)
	if err != nil || second {
		t.Fatalf("duplicate emit should be no-op: inserted=%v err=%v", second, err)
	}

	var eventCount, taskCount int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_events WHERE idempotency_key = $1`, key).Scan(&eventCount)
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM worker_tasks WHERE idempotency_key = $1`, key).Scan(&taskCount)
	if eventCount != 1 || taskCount != 1 {
		t.Fatalf("expected 1 event and 1 task, got event=%d task=%d", eventCount, taskCount)
	}
}

// TestClaimSkipLocked 验证多 worker 认领同一批任务不会重复消费。
func TestClaimSkipLocked(t *testing.T) {
	db := openTestDB(t)
	repo := repository.NewQueueRepo(db)
	ctx := context.Background()
	key := uniqueKey("claim")
	t.Cleanup(func() { cleanupTasks(t, db, key) })

	for i := 0; i < 3; i++ {
		_, err := repo.Emit(ctx,
			&repository.EventInput{EventType: "test.claim", IdempotencyKey: key + "-e" + string(rune('a'+i))},
			&repository.TaskInput{TaskType: types.TaskLedgerSettleRetry, IdempotencyKey: key + "-t" + string(rune('a'+i)),
				Payload: map[string]any{"i": i}})
		if err != nil {
			t.Fatalf("seed task %d: %v", i, err)
		}
	}

	// 注意：全量 go test ./... 时其他包的集成测试会在同一 DB 留下可认领任务，
	// 因此不能假设 Claim 只返回本测试 seed 的 3 条；改为只断言"自己 seed 的任务
	// 被两个 worker 不重不漏地认领"，并对全局认领结果做无重复校验。
	a, err := repo.Claim(ctx, "worker-A", 2, 2*time.Minute)
	if err != nil {
		t.Fatalf("claim A: %v", err)
	}
	b, err := repo.Claim(ctx, "worker-B", 2, 2*time.Minute)
	if err != nil {
		t.Fatalf("claim B: %v", err)
	}

	// 全局：任何任务不能被两个 worker 同时认领（SKIP LOCKED 的核心保证）
	seen := map[string]bool{}
	for _, task := range append(append([]*types.Task{}, a...), b...) {
		if seen[task.ID] {
			t.Fatalf("task %s claimed twice", task.ID)
		}
		seen[task.ID] = true
	}

	// 本测试 seed 的 3 条必须全部被认领，且分属两个 worker（A 至少 1 条、B 至少 1 条）。
	ownedBy := map[string]string{}
	for _, task := range a {
		ownedBy[task.IdempotencyKey] = "A"
	}
	for _, task := range b {
		ownedBy[task.IdempotencyKey] = "B"
	}
	aCount, bCount := 0, 0
	for i := 0; i < 3; i++ {
		k := key + "-t" + string(rune('a'+i))
		if _, ok := ownedBy[k]; !ok {
			t.Fatalf("seeded task %s was not claimed", k)
		}
		if ownedBy[k] == "A" {
			aCount++
		} else {
			bCount++
		}
	}
	if aCount == 0 || bCount == 0 || aCount+bCount != 3 {
		t.Fatalf("seeded tasks should split across both workers, got A=%d B=%d", aCount, bCount)
	}
}

// TestFailRescheduleAndDead 验证失败按退避重排、达上限后进入死信。
func TestFailRescheduleAndDead(t *testing.T) {
	db := openTestDB(t)
	repo := repository.NewQueueRepo(db)
	ctx := context.Background()
	key := uniqueKey("fail")
	t.Cleanup(func() { cleanupTasks(t, db, key) })

	_, err := repo.Emit(ctx,
		&repository.EventInput{EventType: "test.fail", IdempotencyKey: key + "-e"},
		&repository.TaskInput{TaskType: types.TaskLedgerSettleRetry, IdempotencyKey: key + "-t",
			Payload: map[string]any{}, MaxAttempts: 2})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	tasks, err := repo.Claim(ctx, "worker-fail", 1, 2*time.Minute)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("claim: len=%d err=%v", len(tasks), err)
	}
	task := tasks[0]

	// 第一次失败：应重排为 pending 且 run_at 被推后。
	if err := repo.Fail(ctx, task, context.DeadlineExceeded, 200*time.Millisecond); err != nil {
		t.Fatalf("fail #1: %v", err)
	}
	var status string
	var runAt time.Time
	_ = db.QueryRowContext(ctx, `SELECT status, run_at FROM worker_tasks WHERE id = $1`, task.ID).Scan(&status, &runAt)
	if status != types.StatusPending {
		t.Fatalf("after fail #1 status = %s, want pending", status)
	}
	if !runAt.After(time.Now()) {
		t.Fatalf("run_at should be in the future, got %v", runAt)
	}

	// 第二次失败（attempts=2 达到 max_attempts）→ 死信。
	task.Attempts = 2
	if err := repo.Fail(ctx, task, context.DeadlineExceeded, time.Second); err != nil {
		t.Fatalf("fail #2: %v", err)
	}
	_ = db.QueryRowContext(ctx, `SELECT status FROM worker_tasks WHERE id = $1`, task.ID).Scan(&status)
	if status != types.StatusDead {
		t.Fatalf("after fail #2 status = %s, want dead", status)
	}
}

// TestCompleteMarksOutboxProcessed 验证任务成功后同步 Outbox 状态。
func TestCompleteMarksOutboxProcessed(t *testing.T) {
	db := openTestDB(t)
	repo := repository.NewQueueRepo(db)
	ctx := context.Background()
	key := uniqueKey("complete")
	t.Cleanup(func() { cleanupTasks(t, db, key) })

	_, err := repo.Emit(ctx,
		&repository.EventInput{EventType: "test.complete", IdempotencyKey: key + "-e"},
		&repository.TaskInput{TaskType: types.TaskLedgerSettleRetry, IdempotencyKey: key + "-t", Payload: map[string]any{}})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	tasks, err := repo.Claim(ctx, "worker-complete", 1, 2*time.Minute)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("claim: len=%d err=%v", len(tasks), err)
	}
	if err := repo.Complete(ctx, tasks[0], types.Result{Message: "ok", Completed: true}); err != nil {
		t.Fatalf("complete: %v", err)
	}
	var taskStatus, eventStatus string
	_ = db.QueryRowContext(ctx, `SELECT status FROM worker_tasks WHERE id = $1`, tasks[0].ID).Scan(&taskStatus)
	_ = db.QueryRowContext(ctx, `SELECT status FROM outbox_events WHERE id = $1`, tasks[0].OutboxEventID).Scan(&eventStatus)
	if taskStatus != types.StatusSucceeded || eventStatus != "processed" {
		t.Fatalf("statuses: task=%s event=%s", taskStatus, eventStatus)
	}
}
