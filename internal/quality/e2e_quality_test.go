// Package quality_test 端到端验证 Phase 08 验收标准 #3/#4：
// response_format json_schema 下坏输出触发升级重选；质量历史反馈路由评分。
// 需要本地 PostgreSQL（不可用时自动跳过）。
package quality_test

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/app"
	"github.com/modelflow/modelflow/internal/cost"
	"github.com/modelflow/modelflow/internal/database"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	providerrepo "github.com/modelflow/modelflow/internal/provider/repository"
	providerservice "github.com/modelflow/modelflow/internal/provider/service"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	"github.com/modelflow/modelflow/internal/quality"
	"github.com/modelflow/modelflow/internal/quality/repository"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
	"github.com/modelflow/modelflow/internal/router"
	riface "github.com/modelflow/modelflow/internal/router/interface"
	rservice "github.com/modelflow/modelflow/internal/router/service"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
	"github.com/modelflow/modelflow/pkg/idgen"

	_ "github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
)

func openDB(t *testing.T) *database.DB {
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

// fakeChatServer 固定返回给定 content 的 OpenAI 风格 completion。
func fakeChatServer(t *testing.T, content string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cmpl", "object": "chat.completion", "created": 1, "model": "m",
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 8, "completion_tokens": 4, "total_tokens": 12},
		})
	}))
}

type env struct {
	db           *database.DB
	tenantID     string
	provA, provB string
	modelABadID  string
	modelBGoodID string
	chatSvc      *app.ChatService
	routerSvc    *rservice.RoutingService
}

// setupE2E 装配 Provider(坏A/好B) + Cost + Quality + Router + ChatService。
func setupE2E(t *testing.T) *env {
	t.Helper()
	db := openDB(t)
	ctx := context.Background()

	srvBad := fakeChatServer(t, "{oops this is not json") // A：便宜但输出坏
	srvGood := fakeChatServer(t, `{"answer":"42"}`)       // B：贵但输出好
	srvBadURL, srvGoodURL := srvBad.URL, srvGood.URL
	t.Cleanup(func() { srvBad.Close(); srvGood.Close() })

	e := &env{db: db, tenantID: idgen.New(), modelABadID: idgen.New(), modelBGoodID: idgen.New(),
		provA: idgen.New(), provB: idgen.New()}
	provA, provB := e.provA, e.provB

	seed := []struct {
		stmt string
		args []any
	}{
		{`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'quality-e2e', $2)`,
			[]any{e.tenantID, "qe-" + e.tenantID[:8]}},
		{`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, enabled, health_status)
		  VALUES ($1, $2, 'qe-a', 'openai_compatible', $3, true, 'healthy')`, []any{provA, e.tenantID, srvBadURL}},
		{`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, enabled, health_status)
		  VALUES ($1, $2, 'qe-b', 'openai_compatible', $3, true, 'healthy')`, []any{provB, e.tenantID, srvGoodURL}},
		{`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, context_window, capabilities)
		  VALUES ($1, $2, $3, 'qe-model-bad', 'Bad Model', 16000, '[]'::jsonb)`, []any{e.modelABadID, e.tenantID, provA}},
		{`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, context_window, capabilities)
		  VALUES ($1, $2, $3, 'qe-model-good', 'Good Model', 16000, '[]'::jsonb)`, []any{e.modelBGoodID, e.tenantID, provB}},
	}
	t.Cleanup(func() { cleanupE2E(db, e.tenantID) })
	for _, s := range seed {
		if _, err := db.ExecContext(ctx, s.stmt, s.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	masterKey := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	secret, err := providerservice.NewSecretManager(db, masterKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		id, name, url string
	}{{provA, "qe-a", srvBadURL}, {provB, "qe-b", srvGoodURL}} {
		if err := secret.SetSecret(ctx, p.id, "api_key", "k"); err != nil {
			t.Fatalf("set secret: %v", err)
		}
	}
	manager := providerservice.NewProviderManager(providerrepo.NewProviderRepo(db), secret)
	for _, p := range []struct {
		id, name, url string
	}{{provA, "qe-a", srvBadURL}, {provB, "qe-b", srvGoodURL}} {
		if err := manager.RegisterConfig(ctx, &providertypes.ProviderConfig{
			ID: p.id, TenantID: e.tenantID, Name: p.name,
			ProviderType: providertypes.ProviderTypeOpenAICompatible,
			BaseURL:      p.url, Enabled: true,
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	t.Cleanup(func() { manager.Deregister(provA); manager.Deregister(provB) })

	meter := cost.New(db).Meter()
	// A 便宜 → 初始成本优势让 A 排 Top1
	if _, err := meter.CreatePrice(ctx, e.modelABadID, 0.10, 0.20); err != nil {
		t.Fatal(err)
	}
	if _, err := meter.CreatePrice(ctx, e.modelBGoodID, 0.40, 0.80); err != nil {
		t.Fatal(err)
	}

	qualityModule, err := quality.New(db)
	if err != nil {
		t.Fatal(err)
	}
	routerModule, err := router.New(db, meter, nil, manager)
	if err != nil {
		t.Fatal(err)
	}
	routerModule.Service().SetQualityReader(historyReader(qualityModule.History()), 5)

	e.chatSvc = app.NewChatService(manager, db, meter, nil, routerModule.Router(), qualityModule.Evaluator())
	e.routerSvc = routerModule.Service()
	return e
}

func historyReader(repo *repository.ModelHistoryRepo) rservice.QualityReader {
	return func(ctx context.Context) (map[string]rservice.QualitySample, error) {
		m, err := repo.GetModelQualitySummary(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[string]rservice.QualitySample, len(m))
		for id, s := range m {
			out[id] = rservice.QualitySample{AvgScore: s.AvgScore, Samples: s.Samples}
		}
		return out, nil
	}
}

func cleanupE2E(db *database.DB, tenantID string) {
	ctx := context.Background()
	stmts := []string{
		`DELETE FROM model_quality_profiles WHERE tenant_id = $1`,
		`DELETE FROM quality_results WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM usage_ledger WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM provider_credentials WHERE provider_id IN
		   (SELECT id FROM provider_configs WHERE tenant_id = $1)`,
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

func jsonSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"answer": map[string]any{"type": "string"},
		},
		"required": []any{"answer"},
	}
}

func autoJSONReq(id string) gwife.ChatRequest {
	return gwife.ChatRequest{
		Model:     "auto",
		Messages:  []gwife.Message{{Role: "user", Content: "answer with json"}},
		TenantID:  "",
		RequestID: id,
		ResponseFormat: &gwife.ResponseFormat{
			Type:       "json_schema",
			JSONSchema: map[string]any{"name": "answer", "schema": jsonSchema()},
		},
	}
}

// TestE2EQualityUpgradeOnBadJSON 验收 #3：Top1 输出违反 Schema → 自动升级到候选2。
func TestE2EQualityUpgradeOnBadJSON(t *testing.T) {
	e := setupE2E(t)
	ctx := context.Background()
	reqID := "qe-up-" + idgen.NewShort()

	req := autoJSONReq(reqID)
	req.TenantID = e.tenantID
	resp, err := e.chatSvc.ChatCompletion(ctx, req)
	if err != nil {
		t.Fatalf("chat: %v", err)
	}

	if resp.Model != "qe-model-good" {
		t.Errorf("model = %s, want upgraded good model", resp.Model)
	}
	joined := strings.Join(resp.Warnings, " | ")
	if !strings.Contains(joined, "upgrading") {
		t.Errorf("warnings should show upgrade: %s", joined)
	}

	// quality_results：第一条 STRUCTURE_ERROR/triggered，第二条 CONTINUE/none
	var badCat, badDec, goodCat, goodDec string
	err = e.db.QueryRowContext(ctx, `
		SELECT failure_category, upgrade_decision FROM quality_results q
		JOIN call_records c ON c.id = q.call_record_id
		JOIN model_registry m ON m.id = c.model_id
		WHERE m.external_model_id = 'qe-model-bad'
		  AND q.request_record_id = (SELECT id FROM request_records WHERE request_id = $1)`,
		reqID).Scan(&badCat, &badDec)
	if err != nil {
		t.Fatalf("bad quality row: %v", err)
	}
	if badCat != "STRUCTURE_ERROR" || badDec != "triggered" {
		t.Errorf("bad row = %s/%s, want STRUCTURE_ERROR/triggered", badCat, badDec)
	}
	err = e.db.QueryRowContext(ctx, `
		SELECT COALESCE(q.failure_category,''), q.upgrade_decision FROM quality_results q
		JOIN call_records c ON c.id = q.call_record_id
		JOIN model_registry m ON m.id = c.model_id
		WHERE m.external_model_id = 'qe-model-good'
		  AND q.request_record_id = (SELECT id FROM request_records WHERE request_id = $1)`,
		reqID).Scan(&goodCat, &goodDec)
	if err != nil {
		t.Fatalf("good quality row: %v", err)
	}
	if goodCat != "" || goodDec != "none" {
		t.Errorf("good row = %s/%s, want CONTINUE", goodCat, goodDec)
	}

	// call_records 血缘：upgrade  attempt2 parent 指向 attempt1
	var (
		call1, call2, parent sql.NullString
		callType2            string
	)
	if err := e.db.QueryRowContext(ctx, `
		SELECT c1.id::text, c2.id::text, c2.parent_call_id::text, c2.call_type
		FROM call_records c1
		JOIN call_records c2 ON c2.request_record_id = c1.request_record_id
		JOIN model_registry m1 ON m1.id = c1.model_id AND m1.external_model_id = 'qe-model-bad'
		JOIN model_registry m2 ON m2.id = c2.model_id AND m2.external_model_id = 'qe-model-good'
		WHERE c1.request_record_id = (SELECT id FROM request_records WHERE request_id = $1)`,
		reqID).Scan(&call1, &call2, &parent, &callType2); err != nil {
		t.Fatalf("call lineage: %v", err)
	}
	if callType2 != "upgrade" {
		t.Errorf("second call_type = %s, want upgrade", callType2)
	}
	if !parent.Valid || parent.String != call1.String {
		t.Errorf("parent_call_id = %v, want %v", parent, call1)
	}

	// Schema 违规详情应写入 details
	var details string
	if err := e.db.QueryRowContext(ctx, `
		SELECT q.details::text FROM quality_results q
		JOIN call_records c ON c.id = q.call_record_id
		JOIN model_registry m ON m.id = c.model_id
		WHERE m.external_model_id='qe-model-bad'
		  AND q.request_record_id = (SELECT id FROM request_records WHERE request_id = $1)`,
		reqID).Scan(&details); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(details, "json_parse") {
		t.Errorf("details missing json_parse: %s", details)
	}
}

// TestE2EQualityHistoryAffectsRouting 验收 #4：足够样本的质量历史覆盖成本优势。
func TestE2EQualityHistoryAffectsRouting(t *testing.T) {
	e := setupE2E(t)
	ctx := context.Background()

	reqRec := idgen.New()
	if _, err := e.db.ExecContext(ctx,
		`INSERT INTO request_records (id, tenant_id, request_id, status) VALUES ($1, $2, $3, 'succeeded')`,
		reqRec, e.tenantID, "qe-hist-"+reqRec[:8]); err != nil {
		t.Fatalf("seed request record: %v", err)
	}

	seedHistory := func(provID, modelID string, score float64) {
		callID := idgen.New()
		if _, err := e.db.ExecContext(ctx,
			`INSERT INTO call_records (id, request_record_id, provider_id, model_id, call_type, status)
			 VALUES ($1, $2, $3, $4, 'primary', 'succeeded')`,
			callID, reqRec, provID, modelID); err != nil {
			t.Fatalf("seed call record: %v", err)
		}
		repo := repository.NewQualityResultRepo(e.db)
		for i := 0; i < 6; i++ {
			if err := repo.Insert(ctx, &repository.Record{
				RequestRecordID: reqRec, CallRecordID: callID, TenantID: e.tenantID,
				ModelID: modelID, Score: score, Passed: score >= 75,
				UpgradeDecision: qtypes.DecisionContinue,
				EvaluatedAt:     time.Now().Add(-time.Duration(i) * time.Minute),
			}); err != nil {
				t.Fatalf("seed history: %v", err)
			}
		}
	}
	seedHistory(e.provA, e.modelABadID, 10)
	seedHistory(e.provB, e.modelBGoodID, 95)

	// 质量历史回灌在 complex 任务上验证：trivial/simple 现在按产品行为会压低质量
	// 权重（trivial 固定成本/延迟优先，见 algorithm.AdjustWeightsForComplexity），
	// 若在 trivial 输入下断言"质量翻盘"会与新行为冲突。质量历史的价值本就在于
	// 复杂任务里让历史表现好的模型胜出，这里用多步骤+推理+约束+代码+领域的
	// complex 输入，使 task_score 明显高于 50，质量权重随复杂度上升。
	complexPrompt := `请审查以下金融风控系统的 Go 代码架构，分析为什么当前实现存在并发风险，并给出严格精确的修复方案。

约束条件：
1. 必须保持对外接口兼容
2. 不得引入新的第三方依赖
3. 要求包含完整的单元测试
4. 限制修改范围在 pkg/risk 目录
5. 前提是不得影响线上交易流量

请按以下步骤处理：
1. 分析并发风险的根因
2. 列出每个风险的影响等级
3. 给出修复后的代码
4. 编写对应的测试用例
5. 如果无法修复则说明原因，否则给出替代方案

输出要求：以 JSON 格式返回分析报告，并附上风险对比表格。请参考前文给出的接口定义。`
	plan, err := e.routerSvc.Decide(ctx, riface.RoutingInput{
		RequestID: "qe-hist-1", TenantID: e.tenantID,
		Messages: []riface.Message{{Role: "user", Content: complexPrompt}},
		Tools:    1,
	})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if plan.Complexity != string(rtypes.ComplexityComplex) {
		t.Fatalf("complexity = %s, want complex (test input must carry 3+ signals)", plan.Complexity)
	}
	// 成本优势（A 更便宜）不足以抵消质量差（历史分 10 vs 95）→ 好模型登顶
	if plan.Candidates[0].ModelID != e.modelBGoodID {
		t.Errorf("quality history should flip ranking to good model, top = %s", plan.Candidates[0].ModelID)
	}
}
