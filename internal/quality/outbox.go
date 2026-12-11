package quality

import (
	"context"

	wtypes "github.com/modelflow/modelflow/internal/worker/types"
)

// outboxWriter 与 internal/worker.Emitter.Emit 同签名，便于测试替换。
type outboxWriter interface {
	Emit(ctx context.Context, in *wtypes.CompensationInput) error
}

// ProfileRefreshEmitter 将画像刷新请求写入 P0-1 Outbox/Worker 队列。
// 同一次质量结果只会入队一次（幂等键由调用方给出 quality_results.id）。
type ProfileRefreshEmitter struct {
	writer outboxWriter
}

func NewProfileRefreshEmitter(writer outboxWriter) *ProfileRefreshEmitter {
	return &ProfileRefreshEmitter{writer: writer}
}

func (e *ProfileRefreshEmitter) EmitProfileRefresh(ctx context.Context,
	tenantID, modelID, taskType, complexity, idempotencyKey string) error {
	if e == nil || e.writer == nil {
		return nil
	}
	payload := map[string]string{
		"tenant_id":  tenantID,
		"model_id":   modelID,
		"task_type":  taskType,
		"complexity": complexity,
	}
	return e.writer.Emit(ctx, &wtypes.CompensationInput{
		TenantID:       tenantID,
		EventType:      wtypes.EventQualityResultRecorded,
		AggregateType:  "quality_result",
		AggregateID:    idempotencyKey,
		IdempotencyKey: "profile:" + idempotencyKey,
		Payload:        payload,
		TaskType:       wtypes.TaskQualityProfileRefresh,
		TaskPayload:    payload,
	})
}
