// Package worker provides the outbox emitter used by the Application layer
// to enqueue compensation tasks. The consuming loop lives in ./service.
package worker

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/modelflow/modelflow/internal/worker/repository"
	"github.com/modelflow/modelflow/internal/worker/types"
)

// Emitter 实现 app.OutboxWriter：把业务侧补偿请求写入 Outbox + 任务队列。
type Emitter struct {
	repo *repository.QueueRepo
}

// NewEmitter 创建 Emitter。
func NewEmitter(repo *repository.QueueRepo) *Emitter {
	return &Emitter{repo: repo}
}

// Emit 写入一条 Outbox 事件与对应补偿任务（幂等）。
func (e *Emitter) Emit(ctx context.Context, in *types.CompensationInput) error {
	if e == nil || e.repo == nil || in == nil {
		return nil
	}
	inserted, err := e.repo.Emit(ctx, &repository.EventInput{
		TenantID:       in.TenantID,
		EventType:      in.EventType,
		AggregateType:  in.AggregateType,
		AggregateID:    in.AggregateID,
		Payload:        in.Payload,
		IdempotencyKey: in.IdempotencyKey,
	}, &repository.TaskInput{
		TenantID:       in.TenantID,
		TaskType:       in.TaskType,
		Payload:        in.TaskPayload,
		IdempotencyKey: in.TaskType + ":" + in.IdempotencyKey,
	})
	if err != nil {
		return fmt.Errorf("emit compensation: %w", err)
	}
	if inserted {
		slog.Info("compensation outbox event emitted",
			"event_type", in.EventType, "task_type", in.TaskType,
			"idempotency_key", in.IdempotencyKey)
	}
	return nil
}
