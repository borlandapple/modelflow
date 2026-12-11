// Package repository 提供 Worker 队列与 Outbox 的 PostgreSQL 数据访问。
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/worker/types"
)

// EventInput 是写入 Outbox 的输入。
type EventInput struct {
	TenantID       string
	EventType      string
	AggregateType  string
	AggregateID    string
	Payload        any
	IdempotencyKey string
}

// TaskInput 是任务入队输入。
type TaskInput struct {
	OutboxEventID  string
	TenantID       string
	TaskType       string
	Payload        any
	IdempotencyKey string
	MaxAttempts    int
	Priority       int
	RunAt          time.Time
}

// QueueRepo 是队列表的访问层。
type QueueRepo struct {
	db *database.DB
}

// NewQueueRepo 创建仓库。
func NewQueueRepo(db *database.DB) *QueueRepo {
	return &QueueRepo{db: db}
}

// Emit 在单事务中写入一条 Outbox 事件及其补偿任务。
//
// 幂等：相同 idempotency_key 的事件与任务已存在时返回 (false, nil)，不重复入队。
// 事件与任务同事务提交，杜绝"有事件无任务"的裂变。
func (r *QueueRepo) Emit(ctx context.Context, event *EventInput, tasks ...*TaskInput) (bool, error) {
	if event == nil || event.IdempotencyKey == "" {
		return false, fmt.Errorf("emit: event and idempotency_key are required")
	}
	payload, err := marshal(event.Payload)
	if err != nil {
		return false, fmt.Errorf("emit event payload: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("emit: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// ON CONFLICT DO NOTHING 保证幂等；RETURNING 判断是否真的插入。
	var eventID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO outbox_events
			(tenant_id, event_type, aggregate_type, aggregate_id, payload, idempotency_key)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id::text`,
		nullableUUID(event.TenantID), event.EventType, event.AggregateType,
		event.AggregateID, string(payload), event.IdempotencyKey).Scan(&eventID)
	if err == sql.ErrNoRows {
		return false, nil // 已存在，幂等返回
	}
	if err != nil {
		return false, fmt.Errorf("emit: insert outbox event: %w", err)
	}

	for _, t := range tasks {
		if t == nil || t.IdempotencyKey == "" {
			continue
		}
		taskPayload, err := marshal(t.Payload)
		if err != nil {
			return false, fmt.Errorf("emit task payload: %w", err)
		}
		maxAttempts := t.MaxAttempts
		if maxAttempts <= 0 {
			maxAttempts = 5
		}
		priority := t.Priority
		runAt := t.RunAt
		if runAt.IsZero() {
			runAt = time.Now()
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO worker_tasks
				(outbox_event_id, tenant_id, task_type, payload, idempotency_key,
				 max_attempts, priority, run_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8)
			ON CONFLICT (idempotency_key) DO NOTHING`,
			eventID, nullableUUID(t.TenantID), t.TaskType, string(taskPayload),
			t.IdempotencyKey, maxAttempts, priority, runAt)
		if err != nil {
			return false, fmt.Errorf("emit: insert worker task: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("emit: commit: %w", err)
	}
	return true, nil
}

// Claim 原子认领最多 limit 条到期任务。
//
// 用 SELECT ... FOR UPDATE SKIP LOCKED 支持多 Worker 实例并发竞争而不重复处理。
// 同时将过期的 running 锁（worker 崩溃遗留）重置为 pending 后一并参与认领。
func (r *QueueRepo) Claim(ctx context.Context, workerID string, limit int, staleAfter time.Duration) ([]*types.Task, error) {
	if limit <= 0 {
		limit = 1
	}

	// 回收僵死锁：长时间 running 且 locked_at 过期的任务重新入队。
	if _, err := r.db.ExecContext(ctx, `
		UPDATE worker_tasks
		SET status = $1, locked_at = NULL, locked_by = NULL, updated_at = NOW()
		WHERE status = $2 AND locked_at < NOW() - ($3::bigint * interval '1 microsecond')`,
		types.StatusPending, types.StatusRunning, staleAfter.Microseconds()); err != nil {
		return nil, fmt.Errorf("reclaim stale locks: %w", err)
	}

	// 认领必须在单事务内完成：SELECT FOR UPDATE SKIP LOCKED 的行锁只有与
	// 后续 UPDATE 处于同一连接/事务时才能保证原子性，避免多实例重复消费。
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("claim: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `
		SELECT id::text, COALESCE(outbox_event_id::text, ''), COALESCE(tenant_id::text, ''),
		       task_type, payload, idempotency_key, status, attempts, max_attempts,
		       priority, run_at, COALESCE(locked_by, ''), COALESCE(last_error, ''), created_at
		FROM (
			SELECT * FROM worker_tasks
			WHERE status = $1 AND run_at <= NOW()
			ORDER BY priority DESC, created_at
			FOR UPDATE SKIP LOCKED
			LIMIT $2
		) c`,
		types.StatusPending, limit)
	if err != nil {
		return nil, fmt.Errorf("claim tasks: %w", err)
	}

	var tasks []*types.Task
	for rows.Next() {
		t := &types.Task{}
		var payload []byte
		if err := rows.Scan(&t.ID, &t.OutboxEventID, &t.TenantID, &t.TaskType, &payload,
			&t.IdempotencyKey, &t.Status, &t.Attempts, &t.MaxAttempts, &t.Priority,
			&t.RunAt, &t.LockedBy, &t.LastError, &t.CreatedAt); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan task: %w", err)
		}
		t.Payload = payload
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	_ = rows.Close()
	if len(tasks) == 0 {
		_ = tx.Commit()
		return tasks, nil
	}

	for _, t := range tasks {
		if _, err := tx.ExecContext(ctx, `
			UPDATE worker_tasks
			SET status = $1, locked_by = $2, locked_at = NOW(),
			    attempts = attempts + 1, updated_at = NOW()
			WHERE id = $3`,
			types.StatusRunning, workerID, t.ID); err != nil {
			return nil, fmt.Errorf("mark task %s running: %w", t.ID, err)
		}
		t.Status = types.StatusRunning
		t.LockedBy = workerID
		t.Attempts++
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("claim: commit: %w", err)
	}
	return tasks, nil
}

// Complete 标记任务成功，并同步 Outbox 事件为 processed。
func (r *QueueRepo) Complete(ctx context.Context, task *types.Task, result any) error {
	payload, err := marshal(result)
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("complete: begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE worker_tasks
		SET status = $1, result = $2::jsonb, completed_at = NOW(),
		    locked_at = NULL, locked_by = NULL, updated_at = NOW()
		WHERE id = $3`, types.StatusSucceeded, string(payload), task.ID); err != nil {
		return fmt.Errorf("complete task: %w", err)
	}
	if task.OutboxEventID != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE outbox_events
			SET status = 'processed', processed_at = NOW(), updated_at = NOW()
			WHERE id = $1 AND status <> 'processed'`, task.OutboxEventID); err != nil {
			return fmt.Errorf("mark outbox processed: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("complete: commit: %w", err)
	}
	return nil
}

// Fail 处理一次失败：未达上限则按指数退避重排，达到上限则进入死信。
func (r *QueueRepo) Fail(ctx context.Context, task *types.Task, cause error, backoff time.Duration) error {
	errMsg := ""
	if cause != nil {
		errMsg = cause.Error()
	}
	if task.Attempts >= task.MaxAttempts {
		_, err := r.db.ExecContext(ctx, `
			UPDATE worker_tasks
			SET status = $1, last_error = $2, locked_at = NULL, locked_by = NULL,
			    completed_at = NOW(), updated_at = NOW()
			WHERE id = $3`, types.StatusDead, truncate(errMsg, 2000), task.ID)
		if err != nil {
			return fmt.Errorf("mark task dead: %w", err)
		}
		if task.OutboxEventID != "" {
			_, err = r.db.ExecContext(ctx, `
				UPDATE outbox_events SET status = 'dead', error = $2, updated_at = NOW()
				WHERE id = $1`, task.OutboxEventID, truncate(errMsg, 2000))
			if err != nil {
				return fmt.Errorf("mark outbox dead: %w", err)
			}
		}
		return nil
	}

	_, err := r.db.ExecContext(ctx, `
		UPDATE worker_tasks
		SET status = $1, last_error = $2, run_at = NOW() + ($3::bigint * interval '1 microsecond'),
		    locked_at = NULL, locked_by = NULL, updated_at = NOW()
		WHERE id = $4`,
		types.StatusPending, truncate(errMsg, 2000), backoff.Microseconds(), task.ID)
	if err != nil {
		return fmt.Errorf("reschedule task: %w", err)
	}
	return nil
}

// Stats 返回队列各状态计数（供监控与测试使用）。
func (r *QueueRepo) Stats(ctx context.Context) (map[string]int, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM worker_tasks GROUP BY status`)
	if err != nil {
		return nil, fmt.Errorf("queue stats: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, fmt.Errorf("scan stats: %w", err)
		}
		out[status] = count
	}
	return out, rows.Err()
}

// --- helpers ---

func marshal(v any) ([]byte, error) {
	if v == nil {
		return []byte("{}"), nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// nullableUUID 把空字符串转为 SQL NULL，避免 ”::uuid 转换错误。
func nullableUUID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
