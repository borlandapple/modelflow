package repository_test

import (
	"context"
	"math"
	"testing"

	"github.com/modelflow/modelflow/internal/cost/repository"
	"github.com/modelflow/modelflow/internal/cost/service"
	"github.com/modelflow/modelflow/internal/cost/types"
	"github.com/modelflow/modelflow/internal/database"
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
	// 注册在清理之前，保证 cleanup 阶段数据库仍然可用（LIFO）。
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type seedIDs struct {
	tenantID, providerID, modelID, requestRecordID, callRecordID string
}

func seedCostData(t *testing.T, db *database.DB) seedIDs {
	t.Helper()
	ctx := context.Background()
	ids := seedIDs{
		tenantID:        idgen.New(),
		providerID:      idgen.New(),
		modelID:         idgen.New(),
		requestRecordID: idgen.New(),
		callRecordID:    idgen.New(),
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'cost-test', $2)`,
		ids.tenantID, "cost-"+ids.tenantID[:8]); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	t.Cleanup(func() { cleanupCostData(db, ids.tenantID) })

	if _, err := db.ExecContext(ctx,
		`INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url)
		 VALUES ($1, $2, 'cost-test-provider', 'openai_compatible', 'http://localhost:9999')`,
		ids.providerID, ids.tenantID); err != nil {
		t.Fatalf("seed provider: %v", err)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO model_registry (id, tenant_id, provider_id, external_model_id, display_name)
		 VALUES ($1, $2, $3, 'cost-test-model', 'Cost Test Model')`,
		ids.modelID, ids.tenantID, ids.providerID); err != nil {
		t.Fatalf("seed model: %v", err)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO request_records (id, tenant_id, request_id, status)
		 VALUES ($1, $2, $3, 'processing')`,
		ids.requestRecordID, ids.tenantID, "req-"+ids.requestRecordID); err != nil {
		t.Fatalf("seed request record: %v", err)
	}

	if _, err := db.ExecContext(ctx,
		`INSERT INTO call_records (id, request_record_id, provider_id, model_id, call_type, status)
		 VALUES ($1, $2, $3, $4, 'primary', 'succeeded')`,
		ids.callRecordID, ids.requestRecordID, ids.providerID, ids.modelID); err != nil {
		t.Fatalf("seed call record: %v", err)
	}
	return ids
}

// cleanupCostData 按外键依赖顺序清理测试数据。
// 租户级联删除会被 call_records/usage_ledger 的 RESTRICT 外键阻塞，因此显式逐表删除。
func cleanupCostData(db *database.DB, tenantID string) {
	ctx := context.Background()
	stmts := []string{
		`DELETE FROM usage_ledger WHERE tenant_id = $1`,
		`DELETE FROM call_records WHERE request_record_id IN
		   (SELECT id FROM request_records WHERE tenant_id = $1)`,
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

// TestPriceVersioning 覆盖验收标准 #5：价格变更后历史保留，查询返回最新生效版本。
func TestPriceVersioning(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	ids := seedCostData(t, db)
	repo := repository.NewModelPriceRepo(db)

	v1, err := repo.CreateVersion(ctx, ids.modelID, 0.001, 0.002)
	if err != nil {
		t.Fatalf("create v1: %v", err)
	}
	if v1.Version != 1 {
		t.Errorf("v1.Version = %d, want 1", v1.Version)
	}

	v2, err := repo.CreateVersion(ctx, ids.modelID, 0.003, 0.004)
	if err != nil {
		t.Fatalf("create v2: %v", err)
	}
	if v2.Version != 2 {
		t.Errorf("v2.Version = %d, want 2", v2.Version)
	}

	effective, err := repo.GetEffective(ctx, ids.modelID)
	if err != nil || effective == nil {
		t.Fatalf("get effective: %v", err)
	}
	if effective.Version != 2 || effective.InputPricePer1K != 0.003 {
		t.Errorf("effective price = v%d %v, want v2 0.003",
			effective.Version, effective.InputPricePer1K)
	}

	history, err := repo.ListByModel(ctx, ids.modelID)
	if err != nil {
		t.Fatalf("list prices: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("history length = %d, want 2", len(history))
	}
	// 旧版本必须被关闭生效区间，但历史记录保留
	old := history[1]
	if old.Version != 1 || old.EffectiveTo == nil {
		t.Errorf("old version should be closed: version=%d effective_to=%v", old.Version, old.EffectiveTo)
	}
}

// TestUsageLedgerIdempotent 覆盖验收标准 #4 与账本幂等：
// 同一 call_record 重复写入不产生重复记录，且金额按价格版本计算。
func TestUsageLedgerIdempotent(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	ids := seedCostData(t, db)

	priceRepo := repository.NewModelPriceRepo(db)
	price, err := priceRepo.CreateVersion(ctx, ids.modelID, 0.001, 0.002)
	if err != nil {
		t.Fatalf("create price: %v", err)
	}

	ledger := repository.NewUsageLedgerRepo(db)
	cost := service.Compute(1000, 500, price)
	if math.Abs(cost.TotalCost-0.002) > 1e-8 {
		t.Fatalf("computed cost = %v, want 0.002", cost.TotalCost)
	}

	in := &types.UsageInput{
		RequestID:      ids.requestRecordID,
		CallRecordID:   ids.callRecordID,
		TenantID:       ids.tenantID,
		ModelID:        ids.modelID,
		ProviderID:     ids.providerID,
		InputTokens:    1000,
		OutputTokens:   500,
		TotalTokens:    1500,
		TokenPrecision: types.PrecisionProvider,
	}

	rec, err := ledger.Insert(ctx, in, cost, &price.ID)
	if err != nil || rec == nil {
		t.Fatalf("first insert: rec=%v err=%v", rec, err)
	}
	if rec.PriceVersionID == nil || *rec.PriceVersionID != price.ID {
		t.Errorf("price_version_id = %v, want %s", rec.PriceVersionID, price.ID)
	}

	// 重复写入同一 provider call → 不新增记录
	dup, err := ledger.Insert(ctx, in, cost, &price.ID)
	if err != nil {
		t.Fatalf("duplicate insert: %v", err)
	}
	if dup != nil {
		t.Errorf("duplicate insert should be a no-op, got record %s", dup.ID)
	}

	records, err := ledger.List(ctx, types.UsageFilter{TenantID: ids.tenantID})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("ledger rows = %d, want 1", len(records))
	}

	summary, err := ledger.Summarize(ctx, types.UsageFilter{TenantID: ids.tenantID})
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	if summary.Records != 1 || summary.TotalTokens != 1500 {
		t.Errorf("summary = %+v, want 1 record / 1500 tokens", summary)
	}
	if math.Abs(summary.TotalCost-0.002) > 1e-8 {
		t.Errorf("summary total cost = %v, want 0.002", summary.TotalCost)
	}
}
