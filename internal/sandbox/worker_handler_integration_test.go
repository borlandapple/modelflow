package sandbox

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/sandbox/repository"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

type stubRunner struct {
	calls int
	res   Result
	err   error
}

func (s *stubRunner) Run(context.Context, Job) (Result, error) {
	s.calls++
	return s.res, s.err
}

func TestJobHandlerExecutesOnceAndPersistsResult(t *testing.T) {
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
	tenant, jobID := idgen.New(), idgen.New()
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM sandbox_jobs WHERE tenant_id = $1::uuid`, tenant)
		_, _ = db.ExecContext(ctx, `DELETE FROM iam_tenants WHERE id = $1::uuid`, tenant)
	})
	if _, err := db.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'sandbox-worker-test', $2)`,
		tenant, "sbw-"+tenant[:8]); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewJobRepo(db)
	if err := repo.Create(ctx, &repository.JobRecord{
		ID: jobID, TenantID: tenant, Language: LanguagePython,
		Source: "print(1)", SourceSHA256: "sum", SourceBytes: 9,
	}); err != nil {
		t.Fatal(err)
	}

	runner := &stubRunner{res: Result{Executed: true, Passed: true, ExitCode: 0, DurationMs: 7}}
	h := NewJobHandler(repo, runner)
	payload, _ := json.Marshal(map[string]string{"job_id": jobID, "tenant_id": tenant})
	task := &wtypes.Task{Payload: payload, Attempts: 1}
	if err := h(ctx, task); err != nil {
		t.Fatal(err)
	}
	job, _ := repo.Get(ctx, jobID)
	if job.Status != repository.StatusPassed || job.Attempts != 1 || len(job.Result) == 0 {
		t.Errorf("finished job = %+v", job)
	}
	// 幂等：同一任务重复消费不得再次执行不可信代码。
	if err := h(ctx, task); err != nil {
		t.Fatal(err)
	}
	if runner.calls != 1 {
		t.Errorf("runner called %d times, want 1", runner.calls)
	}

	bad, _ := json.Marshal(map[string]string{"job_id": jobID, "tenant_id": idgen.New()})
	if err := h(ctx, &wtypes.Task{Payload: bad}); err == nil {
		t.Error("tenant mismatch must fail closed")
	}
}
