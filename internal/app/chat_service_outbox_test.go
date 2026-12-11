package app

import (
	"context"
	"errors"
	"testing"

	budgettypes "github.com/modelflow/modelflow/internal/budget/types"
	costtypes "github.com/modelflow/modelflow/internal/cost/types"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
)

// failingBudget 让 Settle 与 Release 均失败，用于验证补偿写入。
type failingBudget struct{}

func (*failingBudget) Check(context.Context, string, float64) error { return nil }
func (*failingBudget) Reserve(_ context.Context, _, _ string, _ float64) (*budgettypes.Reservation, error) {
	return &budgettypes.Reservation{ID: "res-fail"}, nil
}
func (*failingBudget) Settle(context.Context, string, float64) error {
	return errors.New("injected settle failure")
}
func (*failingBudget) Release(context.Context, string) error {
	return errors.New("injected release failure")
}

// recordingMeter 让 Record 失败，其余方法返回成功。
type recordingMeter struct{ recordErr error }

func (*recordingMeter) Predict(context.Context, string, int, int) (*costtypes.Prediction, error) {
	return &costtypes.Prediction{TotalCost: 0.05}, nil
}
func (m *recordingMeter) Record(context.Context, *costtypes.UsageInput) (*costtypes.UsageRecord, error) {
	if m.recordErr != nil {
		return nil, m.recordErr
	}
	return &costtypes.UsageRecord{}, nil
}
func (*recordingMeter) Query(context.Context, costtypes.UsageFilter) ([]*costtypes.UsageRecord, error) {
	return nil, nil
}
func (*recordingMeter) Summarize(context.Context, costtypes.UsageFilter) (*costtypes.UsageSummary, error) {
	return nil, nil
}

// recordingOutbox 捕获 emit 调用。
type recordingOutbox struct {
	events []*wtypes.CompensationInput
	err    error
}

func (r *recordingOutbox) Emit(_ context.Context, in *wtypes.CompensationInput) error {
	if r.err != nil {
		return r.err
	}
	cp := *in
	r.events = append(r.events, &cp)
	return nil
}

func (r *recordingOutbox) find(taskType string) *wtypes.CompensationInput {
	for _, e := range r.events {
		if e.TaskType == taskType {
			return e
		}
	}
	return nil
}

func TestSettleFailureEmitsCompensation(t *testing.T) {
	outbox := &recordingOutbox{}
	svc := NewChatService(&fakeExec{}, nil, &recordingMeter{}, &failingBudget{}, nil, nil)
	svc.SetOutbox(outbox)

	svc.settle(context.Background(), "res-fail", &route{modelID: "m1", externalModel: "gpt-a"}, 10, 20)

	got := outbox.find(wtypes.TaskLedgerSettleRetry)
	if got == nil {
		t.Fatalf("no settle compensation emitted; events=%+v", outbox.events)
	}
	if got.EventType != wtypes.EventBudgetSettleFailed || got.IdempotencyKey != "settle:res-fail" {
		t.Fatalf("unexpected event: %+v", got)
	}
	p, ok := got.TaskPayload.(handlerSettlePayload)
	if !ok || p.ReservationID != "res-fail" || p.ActualCost <= 0 {
		t.Fatalf("unexpected task payload: %+v", got.TaskPayload)
	}
}

func TestReleaseFailureEmitsCompensation(t *testing.T) {
	outbox := &recordingOutbox{}
	svc := NewChatService(&fakeExec{}, nil, &recordingMeter{}, &failingBudget{}, nil, nil)
	svc.SetOutbox(outbox)

	svc.release(context.Background(), "res-fail")

	got := outbox.find(wtypes.TaskBudgetReleaseRetry)
	if got == nil {
		t.Fatalf("no release compensation emitted; events=%+v", outbox.events)
	}
	if got.EventType != wtypes.EventBudgetReleaseFailed || got.IdempotencyKey != "release:res-fail" {
		t.Fatalf("unexpected event: %+v", got)
	}
}

func TestUsageRecordFailureEmitsCompensation(t *testing.T) {
	outbox := &recordingOutbox{}
	meter := &recordingMeter{recordErr: errors.New("injected ledger failure")}
	svc := NewChatService(&fakeExec{}, nil, meter, &failingBudget{}, nil, nil)
	svc.SetOutbox(outbox)

	rec := &RequestRecord{ID: "rec-1", RequestID: "req-1"}
	svc.recordUsage(context.Background(), "tenant-1", rec,
		&route{modelID: "m1", externalModel: "gpt-a", providerID: "p1"},
		"call-1", 10, 20, 30, 4, costtypes.PrecisionProvider)

	got := outbox.find(wtypes.TaskLedgerRecordRetry)
	if got == nil {
		t.Fatalf("no usage compensation emitted; events=%+v", outbox.events)
	}
	if got.EventType != wtypes.EventUsageRecordFailed || got.IdempotencyKey != "usage:call-1" {
		t.Fatalf("unexpected event: %+v", got)
	}
	payload, ok := got.TaskPayload.(handlerRecordPayload)
	if !ok || payload.Usage == nil || payload.Usage.CallRecordID != "call-1" {
		t.Fatalf("unexpected record payload: %+v", got.TaskPayload)
	}
	if payload.Usage.InputTokens != 10 || payload.Usage.OutputTokens != 20 || payload.Usage.TotalTokens != 30 || payload.Usage.CachedTokens != 4 {
		t.Fatalf("usage tokens not preserved: %+v", payload.Usage)
	}
}

func TestOutboxEmitFailureDoesNotBreakFlow(t *testing.T) {
	outbox := &recordingOutbox{err: errors.New("outbox unavailable")}
	svc := NewChatService(&fakeExec{}, nil, &recordingMeter{}, &failingBudget{}, nil, nil)
	svc.SetOutbox(outbox)

	// 不应 panic 或返回错误（补偿写入是 best-effort）。
	svc.settle(context.Background(), "res-fail", &route{modelID: "m1"}, 1, 1)
	svc.release(context.Background(), "res-fail")
}

func TestChatCompletionStillSucceedsWithOutboxFailure(t *testing.T) {
	outbox := &recordingOutbox{err: errors.New("outbox unavailable")}
	// 无 DB 时 resolve 依赖唯一健康 Provider 的兜底路径。
	exec := &fakeExec{healthy: []string{"p1"}}
	svc := NewChatService(exec, nil, &recordingMeter{}, &failingBudget{}, nil, nil)
	svc.SetOutbox(outbox)

	req := gwife.ChatRequest{
		Model:     "m1",
		Messages:  []gwife.Message{{Role: "user", Content: "hi"}},
		RequestID: "req-outbox",
		TenantID:  "t1",
	}
	resp, err := svc.ChatCompletion(context.Background(), req)
	if err != nil {
		t.Fatalf("chat completion should succeed despite outbox failure: %v", err)
	}
	if resp == nil || resp.ID == "" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	// 结算与记账失败都应转化为补偿事件（即使 emit 失败也不影响响应）。
	if len(outbox.events) != 0 {
		t.Fatalf("emit failures should not yield captured events")
	}
}
