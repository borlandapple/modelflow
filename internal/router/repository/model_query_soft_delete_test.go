package repository_test

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/router/repository"
)

// F0-4: 路由候选查询必须排除已归档模型，否则软删除形同虚设。
func TestModelQueryRepoListAllExcludesArchived(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	s := seedRouterData(t, db)

	repo := repository.NewModelQueryRepo(db)
	before, err := repo.ListAll(ctx, s.tenantID)
	if err != nil {
		t.Fatalf("list before archive: %v", err)
	}
	found := false
	for _, c := range before {
		if c.ModelID == s.modelID {
			found = true
		}
	}
	if !found {
		t.Fatalf("seeded model missing from candidates before archive")
	}

	if _, err := db.ExecContext(ctx,
		`UPDATE model_registry SET deleted_at = NOW(), enabled = false, status = 'disabled' WHERE id = $1::uuid`,
		s.modelID); err != nil {
		t.Fatalf("archive model: %v", err)
	}

	after, err := repo.ListAll(ctx, s.tenantID)
	if err != nil {
		t.Fatalf("list after archive: %v", err)
	}
	for _, c := range after {
		if c.ModelID == s.modelID {
			t.Fatalf("archived model leaked into routing candidates: %s", c.ModelID)
		}
	}
}
