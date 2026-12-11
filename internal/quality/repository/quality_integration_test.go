package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/quality/repository"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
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

type qualitySeed struct {
	tenantID, providerID, modelID, requestRecordID, callRecordID string
}

func seedQualityData(t *testing.T, db *database.DB) qualitySeed {
	t.Helper()
	ctx := context.Background()
	s := qualitySeed{idgen.New(), idgen.New(), idgen.New(), idgen.New(), idgen.New()}

	inserts := []struct {
		stmt string
		args []any
	}{
		{`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'quality-test', $2)`, []any{s.tenantID, "qt-" + s.tenantID[:8]}},
		{`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url)
		  VALUES ($1, $2, 'qt-prov', 'openai_compatible', 'http://localhost:9997')`, []any{s.providerID, s.tenantID}},
		{`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name)
		  VALUES ($1, $2, $3, 'qt-model', 'QT Model')`, []any{s.modelID, s.tenantID, s.providerID}},
		{`INSERT INTO request_records (id, tenant_id, request_id, status) VALUES ($1, $2, $3, 'succeeded')`,
			[]any{s.requestRecordID, s.tenantID, "req-" + s.requestRecordID[:8]}},
		{`INSERT INTO call_records (id, request_record_id, provider_id, model_id, call_type, status)
		  VALUES ($1, $2, $3, $4, 'primary', 'succeeded')`,
			[]any{s.callRecordID, s.requestRecordID, s.providerID, s.modelID}},
	}
	t.Cleanup(func() { cleanupQualityData(db, s.tenantID) })
	for _, q := range inserts {
		if _, err := db.ExecContext(ctx, q.stmt, q.args...); err != nil {
			t.Fatalf("seed %q: %v", q.stmt, err)
		}
	}
	return s
}

func cleanupQualityData(db *database.DB, tenantID string) {
	ctx := context.Background()
	stmts := []string{
		`DELETE FROM model_quality_profiles WHERE tenant_id = $1`,
		`DELETE FROM quality_results WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM call_records WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
		`DELETE FROM request_records WHERE tenant_id = $1`,
		`DELETE FROM model_registry WHERE tenant_id = $1`,
		`DELETE FROM provider_configs WHERE tenant_id = $1`,
		`DELETE FROM iam_tenants WHERE id = $1`,
	}
	for _, q := range stmts {
		_, _ = db.ExecContext(ctx, q, tenantID)
	}
}

func TestQualityResultRoundTrip(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	seed := seedQualityData(t, db)
	repo := repository.NewQualityResultRepo(db)

	rec := &repository.Record{
		RequestRecordID: seed.requestRecordID,
		CallRecordID:    seed.callRecordID,
		TenantID:        seed.tenantID,
		ModelID:         seed.modelID,
		Score:           42.5,
		Passed:          false,
		FailureCategory: qtypes.CategoryStructureError,
		UpgradeDecision: qtypes.DecisionUpgradeNeeded,
		Details: []qtypes.CheckDetail{
			{Section: qtypes.SectionStructure, Name: "json_schema", Passed: false, Detail: "$.answer: required field missing"},
		},
		DurationMs: 3,
	}
	if err := repo.Insert(ctx, rec); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// 按 TEXT request_id 查询
	textID := "req-" + seed.requestRecordID[:8]
	list, err := repo.List(ctx, repository.ResultFilter{RequestID: textID})
	if err != nil || len(list) != 1 {
		t.Fatalf("list by text request_id: n=%d err=%v", len(list), err)
	}
	got := list[0]
	if got.Score != 42.5 || got.Passed || got.FailureCategory != qtypes.CategoryStructureError ||
		got.UpgradeDecision != qtypes.DecisionUpgradeNeeded {
		t.Errorf("record mismatch: %+v", got)
	}
	if len(got.Details) != 1 || got.Details[0].Name != "json_schema" {
		t.Errorf("details not persisted: %+v", got.Details)
	}
	if got.ModelID != seed.modelID || got.TenantID != seed.tenantID {
		t.Errorf("ids: %+v", got)
	}

	// 按 UUID request_record_id 查询也可命中
	byUUID, err := repo.List(ctx, repository.ResultFilter{RequestID: seed.requestRecordID})
	if err != nil || len(byUUID) != 1 {
		t.Errorf("list by uuid: n=%d err=%v", len(byUUID), err)
	}

	// 缺 NOT NULL 引用时静默跳过
	if err := repo.Insert(ctx, &repository.Record{ModelID: seed.modelID, Score: 1}); err != nil {
		t.Errorf("insert without refs should skip, got %v", err)
	}

	// TenantID 为空：从 request_records 回查补齐（dev 请求无租户场景）
	noTenant := &repository.Record{
		RequestRecordID: seed.requestRecordID, CallRecordID: seed.callRecordID,
		ModelID: seed.modelID, Score: 50, Passed: true,
		FailureCategory: qtypes.CategoryNone, UpgradeDecision: qtypes.DecisionContinue,
	}
	if err := repo.Insert(ctx, noTenant); err != nil {
		t.Fatalf("insert without tenant: %v", err)
	}
	back, err := repo.List(ctx, repository.ResultFilter{RequestID: seed.requestRecordID, Limit: 10})
	if err != nil || len(back) != 2 {
		t.Fatalf("list after no-tenant insert: n=%d err=%v", len(back), err)
	}
	for _, b := range back {
		if b.TenantID != seed.tenantID {
			t.Errorf("tenant backfill failed: %s", b.TenantID)
		}
	}

	agg, err := repo.AggregateByModel(ctx, seed.modelID, 50)
	if err != nil || agg == nil {
		t.Fatalf("aggregate: %v", err)
	}
	// 两条记录：42.5 失败(STRUCTURE_ERROR) + 50 通过
	if agg.Samples != 2 || agg.PassRate != 0.5 || agg.AvgScore != 46.25 {
		t.Errorf("agg = %+v", agg)
	}
	if agg.FailuresByCategory[string(qtypes.CategoryStructureError)] != 1 {
		t.Errorf("failure counts = %v", agg.FailuresByCategory)
	}
}

func TestModelQualitySummary(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	seed := seedQualityData(t, db)
	repo := repository.NewQualityResultRepo(db)
	history := repository.NewModelHistoryRepo(db)

	// 5 条失败(0 分) + 5 条通过(90 分)
	for i := 0; i < 10; i++ {
		rec := &repository.Record{
			RequestRecordID: seed.requestRecordID, CallRecordID: seed.callRecordID,
			TenantID: seed.tenantID, ModelID: seed.modelID,
			Score: float64(i * 9), Passed: i >= 5,
			FailureCategory: qtypes.CategoryNone, UpgradeDecision: qtypes.DecisionContinue,
			EvaluatedAt: time.Now().Add(-time.Duration(i) * time.Minute),
		}
		if err := repo.Insert(ctx, rec); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	summaries, err := history.GetModelQualitySummary(ctx)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	s := summaries[seed.modelID]
	if s.Samples < 10 {
		t.Fatalf("samples = %d, want >= 10", s.Samples)
	}
	// scores 0,9,...,81 avg = 40.5
	if s.AvgScore < 40 || s.AvgScore > 41 {
		t.Errorf("avg = %v, want ~40.5", s.AvgScore)
	}

	stats, err := repo.Stats(ctx)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	found := false
	for _, st := range stats {
		if st.ModelID == seed.modelID {
			found = true
			if st.PassRate < 0.49 || st.PassRate > 0.51 {
				t.Errorf("pass_rate = %v, want 0.5", st.PassRate)
			}
		}
	}
	if !found {
		t.Error("model missing from stats")
	}
}
