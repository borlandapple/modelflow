package repository

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/cost/repository"
	"github.com/modelflow/modelflow/internal/database"
)

const (
	localOllamaProvider = "00000000-0000-0000-0000-000000000010" // seed: ollama
	cloudCompatibleProv = "00000000-0000-0000-0000-000000000011" // seed: openai_compatible
)

func requireProvider(t *testing.T, db *database.DB, id string) {
	t.Helper()
	var n int
	if err := db.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM provider_configs WHERE id = $1::uuid`, id).Scan(&n); err != nil || n == 0 {
		t.Fatalf("seed providers unavailable (id=%s) - migrations/seed not applied: %v", id, err)
	}
}

func createAndReadPrice(t *testing.T, providerID, externalID string) (in, out float64, found bool) {
	t.Helper()
	ctx := context.Background()
	db := softDeleteTestDB(t)
	requireProvider(t, db, providerID)
	repo := NewModelRegistryRepo(db)

	if _, err := db.ExecContext(ctx,
		`DELETE FROM model_registry WHERE provider_id = $1::uuid AND external_model_id = $2`,
		providerID, externalID); err != nil {
		t.Fatalf("pre-clean: %v", err)
	}
	m, created, err := repo.Create(ctx, &CreateInput{
		TenantID: softDeleteTenant, ProviderID: providerID,
		ExternalModelID: externalID, DisplayName: externalID,
		ContextWindow: 4096, Enabled: false,
	})
	if err != nil || m == nil || !created {
		t.Fatalf("create model: %+v created=%v err=%v", m, created, err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM model_registry WHERE id = $1::uuid`, m.ID)
	})

	pr := repository.NewModelPriceRepo(db)
	p, err := pr.GetEffective(ctx, m.ID)
	if err != nil {
		t.Fatalf("get effective price: %v", err)
	}
	if p == nil {
		return 0, 0, false
	}
	return p.InputPricePer1K, p.OutputPricePer1K, true
}

// TestLocalModelCreatedWithZeroPrice 本地 ollama chat 模型创建时自动初始化 0 价。
func TestLocalModelCreatedWithZeroPrice(t *testing.T) {
	in, out, found := createAndReadPrice(t, localOllamaProvider, "zero-price-local-test")
	if !found {
		t.Fatal("local model should have an auto-initialized price")
	}
	if in != 0 || out != 0 {
		t.Fatalf("local price = %v/%v, want 0/0", in, out)
	}
}

// TestCloudModelCreatedWithoutAutoPrice 云端模型不自动建价，仍由管理员显式配置。
func TestCloudModelCreatedWithoutAutoPrice(t *testing.T) {
	_, _, found := createAndReadPrice(t, cloudCompatibleProv, "zero-price-cloud-test")
	if found {
		t.Fatal("cloud model should NOT get an auto-initialized price")
	}
}
