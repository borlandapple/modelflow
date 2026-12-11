package repository

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	ptypes "github.com/modelflow/modelflow/internal/provider/types"
)

func softDeleteTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 2, MaxIdle: 1,
	})
	if err != nil {
		t.Skipf("PostgreSQL unavailable, skipping: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

const (
	softDeleteTenant   = "00000000-0000-0000-0000-000000000001"
	softDeleteProvider = "00000000-0000-0000-0000-000000000010"
)

func cleanupSoftDeleteFixtures(t *testing.T, db *database.DB, modelID, requestID string) {
	t.Helper()
	ctx := context.Background()
	if modelID != "" {
		if _, err := db.ExecContext(ctx, `DELETE FROM router_decisions WHERE selected_model_id = $1::uuid`, modelID); err != nil {
			t.Logf("cleanup router_decisions: %v", err)
		}
	}
	if requestID != "" {
		if _, err := db.ExecContext(ctx, `DELETE FROM request_records WHERE request_id = $1`, requestID); err != nil {
			t.Logf("cleanup request_records: %v", err)
		}
	}
	if modelID != "" {
		if _, err := db.ExecContext(ctx, `DELETE FROM model_registry WHERE id = $1::uuid`, modelID); err != nil {
			t.Logf("cleanup model_registry: %v", err)
		}
	}
}

func insertSoftDeleteModel(t *testing.T, db *database.DB) (*ModelRegistryRepo, string) {
	t.Helper()
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `DELETE FROM model_registry
		WHERE provider_id = $1::uuid AND external_model_id = $2`, softDeleteProvider, "soft-delete-test-model")
	if err != nil {
		t.Fatalf("pre-clean model: %v", err)
	}
	repo := NewModelRegistryRepo(db)
	m, _, err := repo.Create(ctx, &CreateInput{
		TenantID: softDeleteTenant, ProviderID: softDeleteProvider,
		ExternalModelID: "soft-delete-test-model", DisplayName: "soft delete test",
		ContextWindow: 4096, Enabled: true,
	})
	if err != nil || m == nil {
		t.Fatalf("create model: %+v, %v", m, err)
	}
	requestID := "softdelete-" + m.ID
	t.Cleanup(func() { cleanupSoftDeleteFixtures(t, db, m.ID, requestID) })
	return repo, m.ID
}

func TestDeleteModelHardWithoutReferences(t *testing.T) {
	db := softDeleteTestDB(t)
	repo, id := insertSoftDeleteModel(t, db)
	outcome, err := repo.Delete(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Found || outcome.Archived {
		t.Fatalf("expected hard delete, got %+v", outcome)
	}
	m, err := repo.Get(context.Background(), id)
	if err != nil || m != nil {
		t.Fatalf("model should be gone: %+v, %v", m, err)
	}
}

func TestDeleteModelArchivesWhenReferencedAndCanRestore(t *testing.T) {
	db := softDeleteTestDB(t)
	repo, id := insertSoftDeleteModel(t, db)
	ctx := context.Background()
	requestID := "softdelete-" + id

	if _, err := db.ExecContext(ctx, `INSERT INTO request_records (id, tenant_id, request_id, status)
		VALUES ($1::uuid, $2::uuid, $3, 'succeeded')`,
		id, softDeleteTenant, requestID); err != nil {
		t.Fatalf("create request record: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO router_decisions (request_record_id, selected_model_id, complexity_level, tenant_id)
		VALUES ($1::uuid, $2::uuid, 'simple', $3::uuid)`, id, id, softDeleteTenant); err != nil {
		t.Fatalf("create router decision: %v", err)
	}

	outcome, err := repo.Delete(ctx, id)
	if err != nil {
		t.Fatalf("delete should archive instead of failing: %v", err)
	}
	if !outcome.Found || !outcome.Archived {
		t.Fatalf("expected archive, got %+v", outcome)
	}

	m, err := repo.Get(ctx, id)
	if err != nil || m == nil {
		t.Fatalf("archived model must remain in registry: %+v, %v", m, err)
	}
	if m.DeletedAt == nil || m.Enabled || m.Status != "disabled" {
		t.Fatalf("archive state wrong: deleted_at=%v enabled=%v status=%s", m.DeletedAt, m.Enabled, m.Status)
	}

	// F0-4: 归档模型不得通过 Update 悄悄复活，必须走 Restore。
	yes := true
	if _, _, err := repo.Update(ctx, id, &UpdateInput{Enabled: &yes}); err == nil {
		t.Fatal("archived model must not be re-enabled via Update")
	}
	active := "active"
	if _, _, err := repo.Update(ctx, id, &UpdateInput{Status: &active}); err == nil {
		t.Fatal("archived model must not be set active via Update")
	}

	// 默认列表隐藏，include_deleted 可见，数据面不可见
	all, err := repo.List(ctx, ModelFilter{TenantID: softDeleteTenant}, 0, 0)
	if err != nil || containsModel(all, id) {
		t.Fatalf("archived model leaked into default list: %v", err)
	}
	withDeleted, err := repo.List(ctx, ModelFilter{TenantID: softDeleteTenant, IncludeDeleted: true}, 0, 0)
	if err != nil || !containsModel(withDeleted, id) {
		t.Fatalf("archived model missing from include_deleted list: %v", err)
	}
	available, err := repo.ListEnabled(ctx, softDeleteTenant)
	if err != nil || containsModel(available, id) {
		t.Fatalf("archived model leaked into data-plane catalog: %v", err)
	}

	ok, err := repo.Restore(ctx, id)
	if err != nil || !ok {
		t.Fatalf("restore failed: %v, %v", ok, err)
	}
	m, err = repo.Get(ctx, id)
	if err != nil || m == nil || m.DeletedAt != nil || !m.Enabled || m.Status != "active" {
		t.Fatalf("restore state wrong: %+v, %v", m, err)
	}
}

func containsModel(models []*ptypes.AdminModel, id string) bool {
	for _, m := range models {
		if m.ID == id {
			return true
		}
	}
	return false
}
