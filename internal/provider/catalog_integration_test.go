package provider_test

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/provider"
	"github.com/modelflow/modelflow/internal/provider/repository"
)

// 本文件验证 /v1/models 的真实模型来源（migrations/0001 seed 数据）：
// 只返回当前租户、enabled、status=active、chat 类型且 Provider 启用的模型。
func catalogTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 4, MaxIdle: 1,
	})
	if err != nil {
		t.Skipf("PostgreSQL unavailable, skipping catalog integration test: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newCatalog(t *testing.T) *provider.Catalog {
	t.Helper()
	return provider.NewCatalog(repository.NewModelRegistryRepo(catalogTestDB(t)))
}

func hasModelID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestCatalogListModelsTenantScoped(t *testing.T) {
	catalog := newCatalog(t)
	ctx := context.Background()
	const tenantMain = "00000000-0000-0000-0000-000000000001"
	const tenantOther = "aaaaaaaa-0000-0000-0000-000000000001"

	main, err := catalog.ListModels(ctx, tenantMain)
	if err != nil {
		t.Fatal(err)
	}
	var mainIDs []string
	for _, m := range main {
		mainIDs = append(mainIDs, m.ID)
		if !m.Enabled || m.ProviderName == "" || m.RegistryID == "" {
			t.Errorf("incomplete model info: %+v", m)
		}
	}
	if !hasModelID(mainIDs, "qwen3.5:9b") {
		t.Errorf("expected enabled seed model qwen3.5:9b, got %v", mainIDs)
	}
	if hasModelID(mainIDs, "qwen2.5:7b") {
		t.Errorf("disabled model must not be listed: %v", mainIDs)
	}
	if hasModelID(mainIDs, "mock-chat") {
		t.Errorf("model of disabled provider must not be listed: %v", mainIDs)
	}

	other, err := catalog.ListModels(ctx, tenantOther)
	if err != nil {
		t.Fatal(err)
	}
	var otherIDs []string
	for _, m := range other {
		otherIDs = append(otherIDs, m.ID)
	}
	if !hasModelID(otherIDs, "acc-text") {
		t.Errorf("expected other tenant model acc-text, got %v", otherIDs)
	}
	if hasModelID(otherIDs, "qwen3.5:9b") {
		t.Errorf("cross-tenant model leaked: %v", otherIDs)
	}
}

func TestCatalogGetModelByExternalIDAndUUID(t *testing.T) {
	catalog := newCatalog(t)
	ctx := context.Background()
	const tenantMain = "00000000-0000-0000-0000-000000000001"
	const tenantOther = "aaaaaaaa-0000-0000-0000-000000000001"
	const modelUUID = "6f4dc096-7d1d-4d59-b1c5-8b4e339e27ba"

	byExternal, err := catalog.GetModel(ctx, tenantMain, "qwen3.5:9b")
	if err != nil {
		t.Fatal(err)
	}
	if byExternal == nil || byExternal.ID != "qwen3.5:9b" || byExternal.RegistryID != modelUUID {
		t.Fatalf("unexpected model by external id: %+v", byExternal)
	}

	byUUID, err := catalog.GetModel(ctx, tenantMain, modelUUID)
	if err != nil {
		t.Fatal(err)
	}
	if byUUID == nil || byUUID.ID != "qwen3.5:9b" {
		t.Fatalf("unexpected model by uuid: %+v", byUUID)
	}

	crossTenant, err := catalog.GetModel(ctx, tenantOther, "qwen3.5:9b")
	if err != nil {
		t.Fatal(err)
	}
	if crossTenant != nil {
		t.Errorf("cross-tenant lookup must return nil, got %+v", crossTenant)
	}

	disabled, err := catalog.GetModel(ctx, tenantMain, "qwen2.5:7b")
	if err != nil {
		t.Fatal(err)
	}
	if disabled != nil {
		t.Errorf("disabled model must return nil, got %+v", disabled)
	}
}
