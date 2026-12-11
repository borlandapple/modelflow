package quality_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelflow/modelflow/internal/quality"
	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

func TestQualityProfileRefreshWorkerHandler(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	module, err := quality.New(db)
	if err != nil {
		t.Fatal(err)
	}
	h, ok := module.Handlers()[wtypes.TaskQualityProfileRefresh]
	if !ok {
		t.Fatal("quality profile refresh handler not registered")
	}

	tenantID, providerID, modelID, reqID, callID := idgen.New(), idgen.New(), idgen.New(), idgen.New(), idgen.New()
	t.Cleanup(func() {
		cleanup := []struct {
			stmt string
			args []any
		}{
			{`DELETE FROM model_quality_profiles WHERE tenant_id = $1`, []any{tenantID}},
			{`DELETE FROM quality_results WHERE tenant_id = $1`, []any{tenantID}},
			{`DELETE FROM call_records WHERE id = $1::uuid`, []any{callID}},
			{`DELETE FROM request_records WHERE id = $1::uuid`, []any{reqID}},
			{`DELETE FROM model_registry WHERE id = $1::uuid`, []any{modelID}},
			{`DELETE FROM provider_configs WHERE id = $1::uuid`, []any{providerID}},
			{`DELETE FROM iam_tenants WHERE id = $1::uuid`, []any{tenantID}},
		}
		for _, c := range cleanup {
			_, _ = db.ExecContext(ctx, c.stmt, c.args...)
		}
	})

	for _, q := range []struct {
		stmt string
		args []any
	}{
		{`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'profile-worker', $2)`, []any{tenantID, "pw-" + tenantID[:8]}},
		{`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url)
		  VALUES ($1, $2, 'pw-prov', 'openai_compatible', 'http://localhost:9998')`, []any{providerID, tenantID}},
		{`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name)
		  VALUES ($1, $2, $3, 'pw-model', 'PW Model')`, []any{modelID, tenantID, providerID}},
		{`INSERT INTO request_records (id, tenant_id, request_id, status) VALUES ($1, $2, $3, 'succeeded')`,
			[]any{reqID, tenantID, "pw-" + reqID[:8]}},
		{`INSERT INTO call_records (id, request_record_id, provider_id, model_id, call_type, status)
		  VALUES ($1, $2, $3, $4, 'primary', 'succeeded')`, []any{callID, reqID, providerID, modelID}},
	} {
		if _, err := db.ExecContext(ctx, q.stmt, q.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	for i := 0; i < 5; i++ {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO quality_results (
				request_record_id, call_record_id, tenant_id, model_id, score, passed,
				suggested_action, task_type, complexity)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 90, true, 'accept', $5, 'medium')`,
			reqID, callID, tenantID, modelID, qtypes.TaskTypeQA); err != nil {
			t.Fatalf("seed result: %v", err)
		}
	}

	payload, _ := json.Marshal(map[string]string{
		"tenant_id": tenantID, "model_id": modelID, "task_type": qtypes.TaskTypeQA, "complexity": "medium",
	})
	if err := h(ctx, &wtypes.Task{Payload: payload}); err != nil {
		t.Fatalf("refresh handler: %v", err)
	}
	p, err := module.Profiles().Get(ctx, tenantID, modelID, qtypes.TaskTypeQA, "medium")
	if err != nil || p == nil || p.SampleCount != 5 || p.PassRate != 1 {
		t.Fatalf("refreshed profile = %+v, err=%v", p, err)
	}

	// 评估完成后应写出画像刷新事件（异步，不等待统计）。
	fake := &captureProfileEmitter{}
	module.UseProfileRefreshEmitter(fake)
	if _, err := module.Evaluator().Evaluate(ctx, qiface.QualityRequest{
		RequestID: "req-p13", RequestRecordID: reqID, CallRecordID: callID,
		TenantID: tenantID, ModelID: modelID, ModelOutput: "answer",
	}); err != nil {
		t.Fatal(err)
	}
	if fake.idempotencyKey == "" || fake.taskType != qtypes.TaskTypeGeneral || fake.tenantID != tenantID {
		t.Errorf("profile refresh event = %+v", fake)
	}

	// 非法 tenant 的任务应返回错误，交给 Worker 重试/死信逻辑处理。
	if err := h(ctx, &wtypes.Task{Payload: []byte(`{"tenant_id":"bad","model_id":"bad"}`)}); err == nil {
		t.Error("invalid payload should fail")
	}
}

type captureProfileEmitter struct {
	tenantID, modelID, taskType, idempotencyKey string
}

func (c *captureProfileEmitter) EmitProfileRefresh(_ context.Context,
	tenantID, modelID, taskType, complexity, idempotencyKey string) error {
	c.tenantID, c.modelID, c.taskType, c.idempotencyKey = tenantID, modelID, taskType, idempotencyKey
	return nil
}
