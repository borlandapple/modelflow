package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/modelflow/modelflow/internal/sandbox/repository"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/validate"
)

type sandboxTaskPayload struct {
	JobID    string `json:"job_id"`
	TenantID string `json:"tenant_id"`
}

// NewJobHandler 返回 P0-1 Worker 的 code_sandbox_run 处理器。
// 该处理器只允许在 Sandbox Worker 进程中注册；API 服务不得注册。
func NewJobHandler(repo *repository.JobRepo, runner Runner) wtypes.Handler {
	return func(ctx context.Context, task *wtypes.Task) error {
		var in sandboxTaskPayload
		if err := json.Unmarshal(task.Payload, &in); err != nil {
			return fmt.Errorf("decode sandbox task payload: %w", err)
		}
		if !validate.IsUUID(in.JobID) {
			return fmt.Errorf("invalid job_id in sandbox task payload")
		}
		job, err := repo.Get(ctx, in.JobID)
		if err != nil {
			return err
		}
		if job == nil {
			return fmt.Errorf("sandbox job %s not found", in.JobID)
		}
		if in.TenantID != "" && in.TenantID != job.TenantID {
			return fmt.Errorf("sandbox task tenant mismatch")
		}
		// 幂等：终态作业直接成功，不重复执行不可信代码。
		switch job.Status {
		case repository.StatusPassed, repository.StatusFailed, repository.StatusTimeout, repository.StatusError, repository.StatusCanceled:
			return nil
		}
		if err := repo.MarkRunning(ctx, job.ID, task.Attempts); err != nil {
			return err
		}

		res, err := runner.Run(ctx, Job{
			JobID: job.ID, TenantID: job.TenantID, RequestID: job.RequestID,
			CallRecordID: job.CallRecordID, Language: job.Language, Source: job.Source,
		})
		if err != nil {
			_ = repo.Finish(ctx, job.ID, repository.StatusError, nil, err.Error())
			return fmt.Errorf("sandbox runner failed: %w", err)
		}
		raw, marshalErr := json.Marshal(res)
		if marshalErr != nil {
			return fmt.Errorf("marshal sandbox result: %w", marshalErr)
		}
		status := repository.StatusFailed
		switch {
		case !res.Executed:
			status = repository.StatusError
		case res.TimedOut:
			status = repository.StatusTimeout
		case res.Passed:
			status = repository.StatusPassed
		}
		if err := repo.Finish(ctx, job.ID, status, raw, strings.TrimSpace(res.Detail)); err != nil {
			return err
		}
		slog.Info("sandbox job finished", "job_id", job.ID, "status", status,
			"tenant_id", job.TenantID, "duration_ms", res.DurationMs)
		return nil
	}
}
