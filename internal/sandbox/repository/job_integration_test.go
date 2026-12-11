package repository_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/sandbox"
	"github.com/modelflow/modelflow/internal/sandbox/repository"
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

func TestJobRepoLifecycleAndTenantIsolation(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	tenant, other := idgen.New(), idgen.New()
	jobID := idgen.New()
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM sandbox_jobs WHERE tenant_id IN ($1::uuid, $2::uuid)`, tenant, other)
		_, _ = db.ExecContext(ctx, `DELETE FROM iam_tenants WHERE id IN ($1::uuid, $2::uuid)`, tenant, other)
	})
	for _, id := range []string{tenant, other} {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'sandbox-test', $2)`,
			id, "sb-"+id[:8]); err != nil {
			t.Fatalf("seed tenant: %v", err)
		}
	}

	repo := repository.NewJobRepo(db)
	job := &repository.JobRecord{
		ID: jobID, TenantID: tenant, RequestID: "req-sandbox-1",
		Language: sandbox.LanguagePython, Source: "print('secret code')",
		SourceSHA256: "abc", SourceBytes: 18,
	}
	if err := repo.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, jobID)
	if err != nil || got == nil {
		t.Fatalf("get job = %+v, err=%v", got, err)
	}
	if got.Source != job.Source || got.Status != repository.StatusQueued {
		t.Errorf("stored job = %+v", got)
	}
	if err := repo.MarkRunning(ctx, jobID, 1); err != nil {
		t.Fatal(err)
	}
	result, _ := json.Marshal(sandbox.Result{Executed: true, Passed: true, ExitCode: 0})
	if err := repo.Finish(ctx, jobID, repository.StatusPassed, result, ""); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.Get(ctx, jobID)
	if got.Status != repository.StatusPassed || got.Attempts != 1 || got.FinishedAt == nil {
		t.Errorf("finished job = %+v", got)
	}

	list, err := repo.List(ctx, repository.JobFilter{TenantID: tenant})
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, err=%v", list, err)
	}
	if list[0].Source != "" {
		t.Error("list API must never return untrusted source")
	}
	otherList, err := repo.List(ctx, repository.JobFilter{TenantID: other})
	if err != nil || len(otherList) != 0 {
		t.Errorf("cross-tenant list = %+v, err=%v", otherList, err)
	}
}
