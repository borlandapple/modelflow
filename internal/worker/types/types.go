// Package types 定义异步 Worker 的领域类型：任务、事件与状态机。
package types

import (
	"context"
	"encoding/json"
	"time"
)

// 任务类型常量。补偿类任务与 Outbox 事件一一对应。
const (
	TaskLedgerSettleRetry  = "ledger_settle_retry"
	TaskLedgerRecordRetry  = "ledger_record_retry"
	TaskBudgetReleaseRetry = "budget_release_retry"
	// P1-3：质量画像刷新（异步统计，不在请求主链路更新）。
	TaskQualityProfileRefresh = "quality_profile_refresh"
	// P1-2：不可信代码只在独立 Sandbox Worker 中执行，与画像刷新共用 P0-1 Outbox。
	TaskCodeSandboxRun = "code_sandbox_run"
	// 调优 #7：告警 Webhook 通知（API 评估器入队，Worker 异步投递）。
	TaskNotifyWebhook = "notify_webhook"
)

// 事件类型常量（写入 outbox_events.event_type）。
const (
	EventBudgetSettleFailed  = "budget.settle_failed"
	EventUsageRecordFailed   = "usage.record_failed"
	EventBudgetReleaseFailed = "budget.release_failed"
	// P1-3：质量结果已记录，需刷新对应（租户/模型/任务类型/复杂度）画像。
	EventQualityResultRecorded = "quality.result_recorded"
	// P1-2：质量评估检测到显式声明语言的代码输出，请求沙箱执行。
	EventCodeSandboxRequested = "code.sandbox_requested"
	// 调优 #7：告警触发，需向外部 Webhook 投递通知。
	EventAlertFired = "alert.fired"
)

// 任务状态（对应 worker_tasks.status CHECK 约束）。
const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusDead      = "dead"
)

// Task 是一条待执行任务。
type Task struct {
	ID             string
	OutboxEventID  string
	TenantID       string
	TaskType       string
	Payload        json.RawMessage
	IdempotencyKey string
	Status         string
	Attempts       int
	MaxAttempts    int
	Priority       int
	RunAt          time.Time
	LockedBy       string
	LastError      string
	CreatedAt      time.Time
}

// Handler 处理一种任务类型。返回 error 表示本次执行失败，由服务层决定重试或死信。
type Handler func(ctx context.Context, task *Task) error

// Result 是单次任务执行的结果描述（写入 result JSONB）。
type Result struct {
	Message   string `json:"message,omitempty"`
	Attempts  int    `json:"attempts"`
	Completed bool   `json:"completed"`
}

// CompensationInput 是业务层（Application）请求补偿时提供的输入。
// 幂等键由业务方给出，保证同一失败只入队一次。
type CompensationInput struct {
	TenantID       string
	EventType      string
	AggregateType  string
	AggregateID    string
	IdempotencyKey string
	Payload        any // 写入 outbox_events.payload（失败上下文）
	TaskType       string
	TaskPayload    any // 写入 worker_tasks.payload（补偿参数）
}
