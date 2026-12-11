package repository_test

import (
	"context"
	"testing"
	"time"

	rtypes "github.com/modelflow/modelflow/internal/router/types"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/router/repository"
	"github.com/modelflow/modelflow/pkg/idgen"
)

func openTestDB(t *testing.T) *database.DB {
	t.Helper()

	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 10, MaxIdle: 2,
	})
	if err != nil {
		t.Skipf("postgres unavailable, skipping integration test: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type routerSeed struct {
	tenantID, providerID, modelID, requestRecordID string
}

func seedRouterData(t *testing.T, db *database.DB) routerSeed {
	t.Helper()
	ctx := context.Background()
	s := routerSeed{
		tenantID:        idgen.New(),
		providerID:      idgen.New(),
		modelID:         idgen.New(),
		requestRecordID: idgen.New(),
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'router-test', $2)`,
		s.tenantID, "router-"+s.tenantID[:8]); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	t.Cleanup(func() { cleanupRouterData(db, s.tenantID) })

	if _, err := db.ExecContext(ctx,
		`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, health_status)
		 VALUES ($1, $2, 'router-test-provider', 'openai_compatible', 'http://localhost:9998', 'healthy')`,
		s.providerID, s.tenantID); err != nil {
		t.Fatalf("seed provider: %v", err)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name,
		                                    context_window, capabilities)
		 VALUES ($1, $2, $3, 'router-test-model', 'Router Test Model', 16000,
		         '["supports_code", "supports_json_output"]'::jsonb)`,
		s.modelID, s.tenantID, s.providerID); err != nil {
		t.Fatalf("seed model: %v", err)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO request_records (id, tenant_id, request_id, status)
		 VALUES ($1, $2, $3, 'processing')`,
		s.requestRecordID, s.tenantID, "req-"+s.requestRecordID[:8]); err != nil {
		t.Fatalf("seed request record: %v", err)
	}
	return s
}

func cleanupRouterData(db *database.DB, tenantID string) {
	ctx := context.Background()
	stmts := []string{
		`DELETE FROM call_records WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM router_decisions WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1) OR tenant_id = $1::uuid`,
		`DELETE FROM request_records WHERE tenant_id = $1`,
		`DELETE FROM model_price_versions WHERE model_id IN
		   (SELECT id FROM model_registry WHERE tenant_id = $1)`,
		`DELETE FROM model_registry WHERE tenant_id = $1`,
		`DELETE FROM provider_configs WHERE tenant_id = $1`,
		`DELETE FROM iam_tenants WHERE id = $1`,
	}
	for _, q := range stmts {
		if _, err := db.ExecContext(ctx, q, tenantID); err != nil {
			return
		}
	}
}

func TestDecisionRoundTrip(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	seed := seedRouterData(t, db)
	repo := repository.NewDecisionRepo(db)

	d := &rtypes.DecisionLog{
		RequestRecordID: seed.requestRecordID,
		TenantID:        seed.tenantID,
		TraceID:         "trace-abc",
		PromptSummary:   "写一个排序函数",
		Complexity:      rtypes.ComplexityMedium,
		SelectedModelID: seed.modelID,
		FinalScore:      87.5,
		EstimatedCost:   0.0123,
		DecisionReason:  "auto: complexity=medium(signals=2)",
		DurationMs:      12,
		DecidedAt:       time.Now(),
		Candidates: []rtypes.CandidateLog{
			{ModelID: seed.modelID, ProviderID: seed.providerID, ExternalModel: "router-test-model",
				ModelName:     "Router Test Model",
				Scores:        &rtypes.ScoreBreakdown{Quality: 60, Cost: 100, Latency: 90, Reliability: 95, Total: 87.5},
				EstimatedCost: 0.0123},
			{ModelID: idgen.New(), ProviderID: seed.providerID, ExternalModel: "other",
				ExcludedReason: "capability_missing:supports_code"},
		},
	}

	id, err := repo.Insert(ctx, d)
	if err != nil || id == "" {
		t.Fatalf("insert: id=%q err=%v", id, err)
	}

	got, err := repo.Get(ctx, id, "")
	if err != nil || got == nil {
		t.Fatalf("get: %v", err)
	}
	if got.Complexity != rtypes.ComplexityMedium || got.FinalScore != 87.5 {
		t.Errorf("got %+v", got)
	}
	if got.TraceID != "trace-abc" || got.PromptSummary != "写一个排序函数" {
		t.Errorf("trace/summary mismatch: %+v", got)
	}
	if len(got.Candidates) != 2 || got.Candidates[0].Scores == nil ||
		got.Candidates[1].ExcludedReason != "capability_missing:supports_code" {
		t.Errorf("candidates not persisted: %+v", got.Candidates)
	}
	if got.DurationMs != 12 {
		t.Errorf("duration = %d, want 12", got.DurationMs)
	}

	list, err := repo.List(ctx, repository.DecisionFilter{ModelID: seed.modelID, Limit: 10})
	if err != nil || len(list) == 0 {
		t.Fatalf("list: %v (n=%d)", err, len(list))
	}
	found := false
	for _, item := range list {
		if item.ID == id {
			found = true
		}
	}
	if !found {
		t.Error("inserted decision missing from model-filtered list")
	}

	// request_record_id 为空时静默跳过（NOT NULL 列）
	emptyID, err := repo.Insert(ctx, &rtypes.DecisionLog{SelectedModelID: seed.modelID})
	if err != nil || emptyID != "" {
		t.Errorf("insert without request record: id=%q err=%v, want skip", emptyID, err)
	}
}

func TestStrategyActiveAndGetUpdate(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	repo := repository.NewStrategyRepo(db)

	active, err := repo.GetActive(ctx)
	if err != nil {
		t.Fatalf("get active: %v", err)
	}
	if active == nil {
		t.Fatal("no seeded routing_strategies row (migration 0008 not applied)")
	}
	if !active.Enabled || active.MaxCandidates != 3 || active.LatencyColdStartMs != 2000 {
		t.Errorf("seed strategy mismatch: %+v", active)
	}
	if active.Weights.Quality != 0.4 || active.Weights.Cost != 0.3 ||
		active.Weights.Latency != 0.2 || active.Weights.Reliability != 0.1 {
		t.Errorf("seed weights: %+v", active.Weights)
	}
	if active.ExpectedOutput(rtypes.ComplexityComplex) != 1500 {
		t.Errorf("expected output complex = %v", active.ExpectedOutputTokens)
	}

	// 非法权重被拒绝
	bad := *active
	bad.Weights = rtypes.StrategyWeights{Quality: 0.5, Cost: 0.5, Latency: 0.2, Reliability: 0.1}
	if _, err := repo.Update(ctx, active.ID, &bad); err == nil {
		t.Fatal("weights sum 1.3 should be rejected")
	}

	updated, err := repo.Update(ctx, active.ID, &rtypes.Strategy{
		Enabled: true,
		Weights: rtypes.StrategyWeights{Quality: 0.5, Cost: 0.25, Latency: 0.15, Reliability: 0.1},
		ExpectedOutputTokens: map[string]int{
			string(rtypes.ComplexitySimple): 100, string(rtypes.ComplexityMedium): 400, string(rtypes.ComplexityComplex): 1200,
		},
		QualityScores:      map[string]float64{"x": 80},
		LatencyColdStartMs: 1500,
		MaxCandidates:      4,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.MaxCandidates != 4 || updated.LatencyColdStartMs != 1500 || updated.Weights.Quality != 0.5 {
		t.Errorf("updated = %+v", updated)
	}
	t.Cleanup(func() { // 还原 seed 默认值
		_, _ = repo.Update(ctx, active.ID, rtypes.DefaultStrategy())
	})
}

func TestModelQueryListAll(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	seed := seedRouterData(t, db)

	// disabled 模型不应返回
	if _, err := db.ExecContext(ctx,
		`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, enabled, model_type)
		 VALUES ($1, $2, $3, 'disabled-model', 'Disabled', false, 'chat')`,
		idgen.New(), seed.tenantID, seed.providerID); err != nil {
		t.Fatalf("seed disabled model: %v", err)
	}
	// 非字符串元素容忍
	if _, err := db.ExecContext(ctx,
		`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name, capabilities)
		 VALUES ($1, $2, $3, 'weird-caps', 'Weird', '[123, "supports_tools"]'::jsonb)`,
		idgen.New(), seed.tenantID, seed.providerID); err != nil {
		t.Fatalf("seed weird model: %v", err)
	}

	repo := repository.NewModelQueryRepo(db)
	cands, err := repo.ListAll(ctx, seed.tenantID)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(cands) != 2 {
		t.Fatalf("want 2 enabled chat models, got %d: %+v", len(cands), cands)
	}
	for _, c := range cands {
		if c.ExternalModel == "router-test-model" {
			if c.ContextWindow != 16000 || c.HealthStatus != "healthy" {
				t.Errorf("candidate fields: %+v", c)
			}
			if len(c.Capabilities) != 2 || !c.HasCapability(rtypes.CapSupportsCode) {
				t.Errorf("capabilities = %v", c.Capabilities)
			}
		}
		if c.ExternalModel == "weird-caps" && len(c.Capabilities) != 1 {
			t.Errorf("non-string capability elements should be dropped, got %v", c.Capabilities)
		}
	}
}

func TestStatsRepoEWMAAndSuccess(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	seed := seedRouterData(t, db)

	rows := []struct {
		ageMin int
		status string
		lat    int
	}{
		{120, "succeeded", 100}, // 最旧
		{60, "succeeded", 200},
		{30, "failed", 0},
		{10, "succeeded", 300}, // 最新
	}
	for _, r := range rows {
		var latency *int
		if r.lat > 0 {
			v := r.lat
			latency = &v
		}
		if _, err := db.ExecContext(ctx,
			`INSERT INTO call_records (request_record_id, provider_id, model_id, call_type, status, latency_ms, started_at)
			 VALUES ($1, $2, $3, 'primary', $4, $5, NOW() - $6 * INTERVAL '1 minute')`,
			seed.requestRecordID, seed.providerID, seed.modelID, r.status, latency, r.ageMin); err != nil {
			t.Fatalf("seed call record: %v", err)
		}
	}

	repo := repository.NewStatsRepo(db)
	stats, err := repo.GetModelStats(ctx)
	if err != nil {
		t.Fatalf("get stats: %v", err)
	}
	m := stats[seed.modelID]
	if m.LatencySamples != 3 {
		t.Fatalf("latency samples = %d, want 3 (only succeeded rows with latency)", m.LatencySamples)
	}
	// EWMA（由旧到新 100→200→300, α=0.3）：100 → 130 → 181
	if m.LatencyEWMAms < 180 || m.LatencyEWMAms > 182 {
		t.Errorf("ewma = %d, want ~181", m.LatencyEWMAms)
	}
	if m.ReliabilitySamples != 4 {
		t.Errorf("reliability samples = %d, want 4", m.ReliabilitySamples)
	}
	if m.SuccessRate < 0.74 || m.SuccessRate > 0.76 {
		t.Errorf("success rate = %v, want 0.75", m.SuccessRate)
	}
}
