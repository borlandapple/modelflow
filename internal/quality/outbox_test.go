package quality

import (
	"context"
	"testing"

	wtypes "github.com/modelflow/modelflow/internal/worker/types"
)

type captureWriter struct {
	in *wtypes.CompensationInput
}

func (c *captureWriter) Emit(_ context.Context, in *wtypes.CompensationInput) error {
	c.in = in
	return nil
}

func TestProfileRefreshEmitter(t *testing.T) {
	c := &captureWriter{}
	e := NewProfileRefreshEmitter(c)
	if err := e.EmitProfileRefresh(context.Background(), "tenant-1", "model-1",
		"code_generation", "complex", "quality-row-1"); err != nil {
		t.Fatal(err)
	}
	if c.in == nil {
		t.Fatal("no outbox input captured")
	}
	if c.in.TaskType != wtypes.TaskQualityProfileRefresh ||
		c.in.EventType != wtypes.EventQualityResultRecorded ||
		c.in.IdempotencyKey != "profile:quality-row-1" ||
		c.in.TenantID != "tenant-1" || c.in.AggregateID != "quality-row-1" {
		t.Errorf("unexpected outbox input: %+v", c.in)
	}
	payload, ok := c.in.TaskPayload.(map[string]string)
	if !ok || payload["task_type"] != "code_generation" || payload["complexity"] != "complex" {
		t.Errorf("payload = %+v", c.in.TaskPayload)
	}
}

func TestNilProfileRefreshEmitterIsNoop(t *testing.T) {
	var e *ProfileRefreshEmitter
	if err := e.EmitProfileRefresh(context.Background(), "t", "m", "general", "", "k"); err != nil {
		t.Fatalf("nil emitter should be no-op: %v", err)
	}
}
