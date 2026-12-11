package repository_test

import (
	"context"
	"math"
	"testing"

	"github.com/modelflow/modelflow/internal/quality/repository"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

func TestProfileRefreshAndRoutingOverride(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	seed := seedQualityData(t, db)
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM model_quality_profiles WHERE tenant_id = $1`, seed.tenantID)
	})

	// 6 条样本：3 通过 / 3 失败，平均分 75。
	for i := 0; i < 6; i++ {
		passed := i < 3
		score := 50
		cat := "RULE_VIOLATION"
		action := "retry_same_model"
		if passed {
			score, cat, action = 100, "", "accept"
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO quality_results (
				request_record_id, call_record_id, tenant_id, model_id, score, passed,
				failure_category, upgrade_decision, suggested_action, task_type, complexity)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, NULLIF($7,''), $8, $9, $10, $11)`,
			seed.requestRecordID, seed.callRecordID, seed.tenantID, seed.modelID,
			score, passed, cat, "none", action, qtypes.TaskTypeCode, "simple"); err != nil {
			t.Fatalf("seed quality result: %v", err)
		}
	}

	if _, err := db.ExecContext(ctx, `
		INSERT INTO quality_results (
			request_record_id, call_record_id, tenant_id, model_id, score, passed, suggested_action)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 80, true, 'bogus')`,
		seed.requestRecordID, seed.callRecordID, seed.tenantID, seed.modelID); err == nil {
		t.Error("DB CHECK must reject unknown suggested_action")
	}

	repo := repository.NewProfileRepo(db)
	p, err := repo.Refresh(ctx, seed.tenantID, seed.modelID, qtypes.TaskTypeCode, "simple")
	if err != nil {
		t.Fatal(err)
	}
	if p.SampleCount != 6 || p.PassCount != 3 || p.FailureCount != 3 || p.AverageScore != 75 ||
		math.Abs(p.PassRate-0.5) > 1e-6 || math.Abs(p.FailureRate-0.5) > 1e-6 {
		t.Errorf("profile stats = %+v", p)
	}
	if p.Confidence <= 0 || p.Confidence >= 1 || p.ProfileVersion != "v1" {
		t.Errorf("profile metadata = %+v", p)
	}
	if p.DimensionWeights[string(qtypes.DimFactual)] != 0.35 {
		t.Errorf("code task weights = %+v", p.DimensionWeights)
	}

	// 管理员覆盖权重后再次刷新必须保留（刷新只更新统计）。
	custom := map[string]float64{string(qtypes.DimSemantic): 3, string(qtypes.DimStructure): 1}
	updated, err := repo.UpdateWeights(ctx, seed.tenantID, seed.modelID, qtypes.TaskTypeCode, "simple", custom)
	if err != nil {
		t.Fatal(err)
	}
	if updated.DimensionWeights[string(qtypes.DimSemantic)] != 0.75 {
		t.Errorf("updated weights = %+v", updated.DimensionWeights)
	}
	if _, err := repo.Refresh(ctx, seed.tenantID, seed.modelID, qtypes.TaskTypeCode, "simple"); err != nil {
		t.Fatal(err)
	}
	p, err = repo.Get(ctx, seed.tenantID, seed.modelID, qtypes.TaskTypeCode, "simple")
	if err != nil {
		t.Fatal(err)
	}
	if p.DimensionWeights[string(qtypes.DimSemantic)] != 0.75 {
		t.Errorf("refresh must preserve admin weights: %+v", p.DimensionWeights)
	}

	// 租户隔离：另一个租户读不到画像。
	other, err := repo.Get(ctx, "aaaaaaaa-0000-0000-0000-000000000001", seed.modelID, qtypes.TaskTypeCode, "simple")
	if err != nil || other != nil {
		t.Errorf("cross tenant profile = %+v, err=%v", other, err)
	}

	// 路由质量信号：画像样本>=5 时覆盖静态分。
	if _, err := db.ExecContext(ctx, `
		UPDATE model_quality_profiles SET average_score = 95, sample_count = 10
		WHERE tenant_id = $1::uuid AND model_id = $2::uuid`, seed.tenantID, seed.modelID); err != nil {
		t.Fatal(err)
	}
	summary, err := repository.NewModelHistoryRepo(db).GetModelQualitySummary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := summary[seed.modelID]
	if !ok || got.Source != "profile" || got.AvgScore != 95 || got.ProfileSamples != 10 {
		t.Errorf("routing summary = %+v (found=%v)", got, ok)
	}
}
