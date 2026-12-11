package repository_test

import (
	"context"
	"math"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/prompt/repository"
	"github.com/modelflow/modelflow/internal/prompt/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// TestOptimizationBenefitPersistence 验证 P1-7：优化成本与三元组写入/读回。
func TestOptimizationBenefitPersistence(t *testing.T) {
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 10, MaxIdle: 2,
	})
	if err != nil {
		t.Skipf("postgres unavailable, skipping integration test: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	repo := repository.NewOptimizationRecordRepo(db)
	requestID := "opt-benefit-" + idgen.New()

	rec, err := repo.Save(ctx, types.RecordInput{
		RequestID:        requestID,
		TenantID:         "00000000-0000-0000-0000-000000000001",
		ModelID:          "00000000-0000-0000-0000-000000000001",
		RuleVersion:      "test-v1",
		Status:           types.StatusSucceeded,
		ValidationStatus: "passed",
		OriginalTokens:   1000,
		OptimizedTokens:  800,
		OptimizationCost: 0.2,
		OriginalSnapshot: `[{"role":"user","content":"hello world"}]`,
		OptimizedSnapshot: `[{"role":"user","content":"hello"}]`,
		Metadata: map[string]any{
			"benefit": map[string]any{
				"gross_saving": 0.5, "optimization_cost": 0.2,
				"net_saving": 0.3, "currency": "USD", "price_source": "priced",
			},
		},
	})
	if err != nil {
		t.Fatalf("save optimization record: %v", err)
	}
	if math.Abs(rec.OptimizationCost-0.2) > 1e-9 {
		t.Errorf("optimization_cost = %v, want 0.2", rec.OptimizationCost)
	}

	detail, err := repo.GetByID(ctx, rec.ID)
	if err != nil {
		t.Fatalf("get optimization record: %v", err)
	}
	if detail.Run == nil {
		t.Fatal("nil run in detail")
	}
	if math.Abs(detail.Run.GrossSaving-0.5) > 1e-9 ||
		math.Abs(detail.Run.NetSaving-0.3) > 1e-9 ||
		math.Abs(detail.Run.OptimizationCost-0.2) > 1e-9 {
		t.Errorf("benefit not restored: %+v", detail.Run)
	}
	if detail.Run.Currency != "USD" {
		t.Errorf("currency = %s, want USD", detail.Run.Currency)
	}
}
