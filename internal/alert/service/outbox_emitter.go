package service

import (
	"context"
	"encoding/json"
	"fmt"

	atypes "github.com/modelflow/modelflow/internal/alert/types"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// AlertOutboxEmitter 把告警事件投递包装成 notify_webhook 任务，
// 复用 Worker 的 Outbox 退避与死信机制。Webhook URL 作为任务 payload 传递，
// 由 Worker 侧 handler 读取；不会把任何密钥写入 payload。
type AlertOutboxEmitter struct {
	emit func(ctx context.Context, eventType, tenantID, aggregateID, idempotency string, payload, taskPayload any) error
}

// NewAlertOutboxEmitter 接受一个把告警包装入队的函数，避免 alert 包直接依赖
// worker/repository 的具体类型（便于单测）。
func NewAlertOutboxEmitter(emit func(ctx context.Context, eventType, tenantID, aggregateID, idempotency string, payload, taskPayload any) error) *AlertOutboxEmitter {
	return &AlertOutboxEmitter{emit: emit}
}

// EmitAlert 实现 EventEmitter。为每个 Webhook 目标入队一个 notify_webhook 任务。
func (e *AlertOutboxEmitter) EmitAlert(ctx context.Context, ev *atypes.Event, rule *atypes.Rule) error {
	if e == nil || e.emit == nil || ev == nil || rule == nil {
		return nil
	}
	body, err := json.Marshal(atypes.WebhookPayload{
		Event: "alert.fired", RuleID: rule.ID, RuleName: rule.Name,
		Kind: string(ev.Kind), Severity: string(ev.Severity), TenantID: ev.TenantID,
		Observed: ev.Observed, Threshold: ev.Threshold, Message: ev.Message,
		Dimensions: ev.Dimensions, FiredAt: ev.FiredAt.Format("2006-01-02T15:04:05Z07:00"),
	})
	if err != nil {
		return fmt.Errorf("marshal alert webhook body: %w", err)
	}
	lastErr := error(nil)
	for i, url := range rule.Webhooks {
		if url == "" {
			continue
		}
		taskPayload := map[string]any{"url": url, "body": json.RawMessage(body),
			"rule_id": rule.ID, "event_id": ev.ID}
		idem := fmt.Sprintf("alert:%s:%s:%s:%d", rule.ID, ev.TenantID, ev.FiredAt.Format("200601021504"), i)
		if err := e.emit(ctx, wtypes.EventAlertFired, ev.TenantID, ev.ID, idem, ev, taskPayload); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

// NewID 供装配层生成事件 ID 的便捷入口。
func NewID() string { return idgen.New() }
