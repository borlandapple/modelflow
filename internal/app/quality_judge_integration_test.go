package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelflow/modelflow/internal/cost"
	"github.com/modelflow/modelflow/internal/database"
	providerrepo "github.com/modelflow/modelflow/internal/provider/repository"
	providerservice "github.com/modelflow/modelflow/internal/provider/service"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	"github.com/modelflow/modelflow/pkg/idgen"

	_ "github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
)

// TestQualityJudgeRecordsUsageInLedger 验证 Judge 调用通过统一链路进入 call_records 与 usage_ledger（P1-1）。
func TestQualityJudgeRecordsUsageInLedger(t *testing.T) {
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 5, MaxIdle: 1,
	})
	if err != nil {
		t.Skipf("PostgreSQL unavailable, skipping judge ledger test: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	tenantID, providerID, modelID := idgen.New(), idgen.New(), idgen.New()
	requestID := "judge-ledger-" + idgen.New()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "judge", "object": "chat.completion", "created": 1, "model": "judge",
			"choices": []any{map[string]any{
				"index": 0, "message": map[string]any{
					"role":    "assistant",
					"content": `{"score":88,"result":"pass","reason":"覆盖任务","evidence":"见输出第二段"}`,
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 20, "total_tokens": 120},
		})
	}))
	t.Cleanup(upstream.Close)

	seed := []struct {
		stmt string
		args []any
	}{
		{`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'judge-test', $2)`, []any{tenantID, "j-" + tenantID[:8]}},
		{`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, enabled, health_status)
		  VALUES ($1,$2,'judge-upstream','openai_compatible',$3,true,'healthy')`, []any{providerID, tenantID, upstream.URL}},
		{`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, context_window, capabilities)
		  VALUES ($1,$2,$3,'judge-model','Judge Model',16000,'[]'::jsonb)`, []any{modelID, tenantID, providerID}},
	}
	for _, s := range seed {
		if _, err := db.ExecContext(ctx, s.stmt, s.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	t.Cleanup(func() {
		stmts := []string{
			`DELETE FROM usage_ledger WHERE request_record_id IN (SELECT id FROM request_records WHERE tenant_id = $1)`,
			`DELETE FROM provider_credentials WHERE provider_id IN (SELECT id FROM provider_configs WHERE tenant_id = $1)`,
			`DELETE FROM call_records WHERE request_record_id IN (SELECT id FROM request_records WHERE tenant_id = $1)`,
			`DELETE FROM request_records WHERE tenant_id = $1`,
			`DELETE FROM model_price_versions WHERE model_id IN (SELECT id FROM model_registry WHERE tenant_id = $1)`,
			`DELETE FROM model_registry WHERE tenant_id = $1`,
			`DELETE FROM provider_configs WHERE tenant_id = $1`,
			`DELETE FROM iam_tenants WHERE id = $1`,
		}
		for _, q := range stmts {
			_, _ = db.ExecContext(ctx, q, tenantID)
		}
	})

	masterKey := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	secret, err := providerservice.NewSecretManager(db, masterKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := secret.SetSecret(ctx, providerID, "api_key", "k"); err != nil {
		t.Fatal(err)
	}
	manager := providerservice.NewProviderManager(providerrepo.NewProviderRepo(db), secret)
	if err := manager.RegisterConfig(ctx, &providertypes.ProviderConfig{
		ID: providerID, TenantID: tenantID, Name: "judge-upstream",
		ProviderType: providertypes.ProviderTypeOpenAICompatible, BaseURL: upstream.URL, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { manager.Deregister(providerID) })

	meter := cost.New(db).Meter()
	if _, err := meter.CreatePrice(ctx, modelID, 0.01, 0.02); err != nil {
		t.Fatal(err)
	}

	// 显式指定模型，避免 resolveRoute("") 按全库字典序选到其它租户的健康业务模型。
	judge := NewQualityJudge(NewAuxModelService(db, manager, meter), "judge-model")
	out, err := judge.Evaluate(ctx, qiface.JudgeInput{
		RequestID: requestID, TenantID: tenantID, SystemPrompt: "judge system", UserPrompt: "judge user",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Cost <= 0 || out.TotalTokens != 120 {
		t.Fatalf("judge usage not captured: %+v", out)
	}

	var callCount, ledgerCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM call_records c
		JOIN request_records rr ON rr.id = c.request_record_id
		WHERE rr.request_id = $1 AND c.model_id = $2::uuid`, requestID, modelID).Scan(&callCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM usage_ledger l
		JOIN request_records rr ON rr.id = l.request_record_id
		WHERE rr.request_id = $1 AND l.model_id = $2::uuid`, requestID, modelID).Scan(&ledgerCount); err != nil {
		t.Fatal(err)
	}
	if callCount != 1 || ledgerCount != 1 {
		t.Errorf("judge accounting: call_records=%d usage_ledger=%d, want 1/1", callCount, ledgerCount)
	}
}
