// Package router_test 端到端验证 Phase 07 验收标准 #3：
// Provider 返回 503 时 AUTO 路由自动切换到第 2 候选，并完整落库决策与调用记录。
// 需要本地 PostgreSQL（不可用时自动跳过）。
package router_test

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	// 适配器通过 init() 自注册工厂
	_ "github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"

	"github.com/modelflow/modelflow/internal/app"
	"github.com/modelflow/modelflow/internal/cost"
	"github.com/modelflow/modelflow/internal/database"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	providerrepo "github.com/modelflow/modelflow/internal/provider/repository"
	providerservice "github.com/modelflow/modelflow/internal/provider/service"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	"github.com/modelflow/modelflow/internal/router"
	"github.com/modelflow/modelflow/pkg/idgen"
)

func openE2EDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 10, MaxIdle: 2,
	})
	if err != nil {
		t.Skipf("postgres unavailable, skipping e2e test: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// fakeOpenAI 创建一个 OpenAI 兼容假 Provider：status=503 时始终报错，
// 否则返回一条正常 completion。
func fakeOpenAI(t *testing.T, status int, content string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"error":{"message":"boom","type":"server_error"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "cmpl-e2e",
			"object":  "chat.completion",
			"created": 1,
			"model":   "e2e-model",
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{
				"prompt_tokens": 12, "completion_tokens": 5, "total_tokens": 17,
			},
		})
	}))
}

func TestE2EAutoRoutingFailoverOn503(t *testing.T) {
	db := openE2EDB(t)
	ctx := context.Background()

	srv503 := fakeOpenAI(t, http.StatusServiceUnavailable, "")
	defer srv503.Close()
	srvOK := fakeOpenAI(t, http.StatusOK, "hello from backup model")
	defer srvOK.Close()

	tenantID := idgen.New()
	providerA := idgen.New() // 便宜但 503
	providerB := idgen.New() // 稍贵但正常
	modelA := idgen.New()
	modelB := idgen.New()

	seed := []struct {
		stmt string
		args []any
	}{
		{`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'router-e2e', $2)`,
			[]any{tenantID, "e2e-" + tenantID[:8]}},
		{`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, enabled, health_status)
		  VALUES ($1, $2, 'e2e-provider-a', 'openai_compatible', $3, true, 'healthy')`,
			[]any{providerA, tenantID, srv503.URL}},
		{`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, enabled, health_status)
		  VALUES ($1, $2, 'e2e-provider-b', 'openai_compatible', $3, true, 'healthy')`,
			[]any{providerB, tenantID, srvOK.URL}},
		{`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, context_window, capabilities)
		  VALUES ($1, $2, $3, 'e2e-model-a', 'E2E Model A', 16000, '[]'::jsonb)`,
			[]any{modelA, tenantID, providerA}},
		{`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, context_window, capabilities)
		  VALUES ($1, $2, $3, 'e2e-model-b', 'E2E Model B', 16000, '[]'::jsonb)`,
			[]any{modelB, tenantID, providerB}},
	}
	t.Cleanup(func() { cleanupE2E(db, tenantID) })
	for _, s := range seed {
		if _, err := db.ExecContext(ctx, s.stmt, s.args...); err != nil {
			t.Fatalf("seed %q: %v", s.stmt, err)
		}
	}

	// 装配真实模块：ProviderManager（带密钥）+ Cost + Router + ChatService
	masterKey := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	secret, err := providerservice.NewSecretManager(db, masterKey)
	if err != nil {
		t.Fatalf("secret manager: %v", err)
	}
	if err := secret.SetSecret(ctx, providerA, "api_key", "key-a"); err != nil {
		t.Fatalf("set secret a: %v", err)
	}
	if err := secret.SetSecret(ctx, providerB, "api_key", "key-b"); err != nil {
		t.Fatalf("set secret b: %v", err)
	}

	pRepo := providerrepo.NewProviderRepo(db)
	manager := providerservice.NewProviderManager(pRepo, secret)
	for _, p := range []struct {
		id, name, url string
	}{
		{providerA, "e2e-provider-a", srv503.URL},
		{providerB, "e2e-provider-b", srvOK.URL},
	} {
		if err := manager.RegisterConfig(ctx, &providertypes.ProviderConfig{
			ID: p.id, TenantID: tenantID, Name: p.name,
			ProviderType: providertypes.ProviderTypeOpenAICompatible,
			BaseURL:      p.url, Enabled: true,
		}); err != nil {
			t.Fatalf("register provider %s: %v", p.name, err)
		}
	}
	t.Cleanup(func() { manager.Deregister(providerA); manager.Deregister(providerB) })

	costModule := cost.New(db)
	meter := costModule.Meter()
	// A 更便宜：AUTO 应先选 A → 503 → 切 B
	if _, err := meter.CreatePrice(ctx, modelA, 0.10, 0.20); err != nil {
		t.Fatalf("price a: %v", err)
	}
	if _, err := meter.CreatePrice(ctx, modelB, 0.40, 0.80); err != nil {
		t.Fatalf("price b: %v", err)
	}

	routerModule, err := router.New(db, meter, nil, manager)
	if err != nil {
		t.Fatalf("router module: %v", err)
	}
	chatSvc := app.NewChatService(manager, db, meter, nil, routerModule.Router(), nil)

	reqID := "e2e-" + idgen.NewShort()
	resp, err := chatSvc.ChatCompletion(ctx, gwife.ChatRequest{
		Model:     "auto",
		Messages:  []gwife.Message{{Role: "user", Content: "say hi"}},
		TenantID:  tenantID,
		RequestID: reqID,
	})
	if err != nil {
		t.Fatalf("chat completion: %v", err)
	}

	// 1. 最终由 B 应答
	if resp.Model != "e2e-model-b" {
		t.Errorf("model = %s, want e2e-model-b", resp.Model)
	}
	if resp.Choices[0].Message.Content != "hello from backup model" {
		t.Errorf("content = %q", resp.Choices[0].Message.Content)
	}
	if len(resp.Warnings) == 0 {
		t.Error("warnings should mention AUTO routing")
	}

	// 2. 决策日志：Top1 是 A，candidates 含两条且评分完整
	var (
		decisionID   string
		selectedID   string
		candidates   json.RawMessage
		durationNull bool
	)
	err = db.QueryRowContext(ctx, `
		SELECT d.id::text, d.selected_model_id::text, d.candidates, d.duration_ms IS NULL
		FROM router_decisions d
		JOIN request_records rr ON rr.id = d.request_record_id
		WHERE rr.request_id = $1`, reqID).Scan(&decisionID, &selectedID, &candidates, &durationNull)
	if err != nil {
		t.Fatalf("decision row: %v", err)
	}
	if selectedID != modelA {
		t.Errorf("decision Top1 = %s, want cheaper model A %s", selectedID, modelA)
	}
	var candList []struct {
		ModelID        string `json:"model_id"`
		ExcludedReason string `json:"excluded_reason"`
		Scores         *struct {
			Total float64 `json:"total"`
		} `json:"scores"`
	}
	if err := json.Unmarshal(candidates, &candList); err != nil || len(candList) != 2 {
		t.Fatalf("candidates = %s (err %v)", candidates, err)
	}
	if candList[0].ModelID != modelA || candList[0].Scores == nil {
		t.Errorf("first candidate should be scored A: %+v", candList[0])
	}

	// 3. call_records：attempt1 primary 失败 + attempt2 retry 成功，均关联决策
	type callRow struct {
		callType string
		status   string
		attempt  int
		hasDec   bool
	}
	rows, err := db.QueryContext(ctx, `
		SELECT cr.call_type, cr.status, cr.attempt_number, cr.router_decision_id IS NOT NULL
		FROM call_records cr
		JOIN request_records rr ON rr.id = cr.request_record_id
		WHERE rr.request_id = $1 ORDER BY cr.attempt_number`, reqID)
	if err != nil {
		t.Fatalf("call rows: %v", err)
	}
	defer rows.Close()
	var calls []callRow
	for rows.Next() {
		var c callRow
		if err := rows.Scan(&c.callType, &c.status, &c.attempt, &c.hasDec); err != nil {
			t.Fatalf("scan call: %v", err)
		}
		calls = append(calls, c)
	}
	if len(calls) != 2 {
		t.Fatalf("want 2 call attempts, got %+v", calls)
	}
	if calls[0].callType != "primary" || calls[0].status != "failed" || !calls[0].hasDec {
		t.Errorf("attempt1 = %+v, want primary/failed/linked-decision", calls[0])
	}
	if calls[1].callType != "retry" || calls[1].status != "succeeded" || !calls[1].hasDec {
		t.Errorf("attempt2 = %+v, want retry/succeeded/linked-decision", calls[1])
	}

	// 4. usage_ledger 只有成功的一次
	var ledger int
	err = db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM usage_ledger ul
		JOIN request_records rr ON rr.id = ul.request_record_id
		WHERE rr.request_id = $1`, reqID).Scan(&ledger)
	if err != nil {
		t.Fatalf("ledger count: %v", err)
	}
	if ledger != 1 {
		t.Errorf("ledger rows = %d, want 1 (failed attempt not billed)", ledger)
	}

	// 5. 请求记录成功收尾
	var status string
	if err := db.QueryRowContext(ctx,
		`SELECT status FROM request_records WHERE request_id = $1`, reqID).Scan(&status); err != nil {
		if err != sql.ErrNoRows {
			t.Fatalf("request status: %v", err)
		}
	}
	if status != "succeeded" {
		t.Errorf("request_records.status = %s, want succeeded", status)
	}
}

func cleanupE2E(db *database.DB, tenantID string) {
	ctx := context.Background()
	stmts := []string{
		`DELETE FROM usage_ledger WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM call_records WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM router_decisions WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM request_records WHERE tenant_id = $1`,
		`DELETE FROM provider_credentials WHERE provider_id IN
		   (SELECT id FROM provider_configs WHERE tenant_id = $1)`,
		`DELETE FROM model_price_versions WHERE model_id IN
		   (SELECT id FROM model_registry WHERE tenant_id = $1)`,
		`DELETE FROM model_registry WHERE tenant_id = $1`,
		`DELETE FROM provider_configs WHERE tenant_id = $1`,
		`DELETE FROM iam_tenants WHERE id = $1`,
	}
	for _, q := range stmts {
		_, _ = db.ExecContext(ctx, q, tenantID)
	}
}
