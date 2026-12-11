// Package repository 持久化 P1-2 代码沙箱作业（P0-1 Outbox 的任务镜像）。
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/database"
)

// JobRecord 是 sandbox_jobs 的一行。Source 只在工作器内部使用，禁止出现在 API JSON 中。
type JobRecord struct {
	ID           string          `json:"id"`
	TenantID     string          `json:"tenant_id"`
	RequestID    string          `json:"request_id,omitempty"`
	CallRecordID string          `json:"call_record_id,omitempty"`
	ModelID      string          `json:"model_id,omitempty"`
	Language     string          `json:"language"`
	Status       string          `json:"status"`
	Source       string          `json:"-"`
	SourceSHA256 string          `json:"source_sha256"`
	SourceBytes  int             `json:"source_bytes"`
	Result       json.RawMessage `json:"result,omitempty"`
	Error        string          `json:"error,omitempty"`
	Attempts     int             `json:"attempts"`
	CreatedAt    time.Time       `json:"created_at"`
	StartedAt    *time.Time      `json:"started_at,omitempty"`
	FinishedAt   *time.Time      `json:"finished_at,omitempty"`
}

// JobFilter 中 TenantID 必填；管理端不得跨租户查看代码内容。
type JobFilter struct {
	TenantID string
	Status   string
	Limit    int
	Offset   int
}

// 作业状态与 0023 迁移的 CHECK 约束保持一致。
const (
	StatusQueued   = "queued"
	StatusRunning  = "running"
	StatusPassed   = "passed"
	StatusFailed   = "failed"
	StatusTimeout  = "timeout"
	StatusError    = "error"
	StatusCanceled = "cancelled"
)

// DevTenantID 与其他管理接口的默认开发租户保持一致；生产应由调用方显式传 tenant_id。
const DevTenantID = "00000000-0000-0000-0000-000000000001"

type JobRepo struct{ db *database.DB }

func NewJobRepo(db *database.DB) *JobRepo { return &JobRepo{db: db} }

type jobPayload struct {
	Language     string `json:"language"`
	Source       string `json:"source"`
	RequestID    string `json:"request_id,omitempty"`
	CallRecordID string `json:"call_record_id,omitempty"`
	ModelID      string `json:"model_id,omitempty"`
}

func nullString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// Create 写入 queued 作业。幂等由 Outbox 的 idempotency_key 保证，这里不做冲突吞掉。
func (r *JobRepo) Create(ctx context.Context, job *JobRecord) error {
	payload, err := json.Marshal(jobPayload{
		Language: job.Language, Source: job.Source,
		RequestID: job.RequestID, CallRecordID: job.CallRecordID, ModelID: job.ModelID,
	})
	if err != nil {
		return fmt.Errorf("marshal sandbox payload: %w", err)
	}
	const query = `
		INSERT INTO sandbox_jobs
			(id, tenant_id, request_id, call_record_id, model_id, language, status,
			 source_sha256, source_bytes, payload)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4, '')::uuid, NULLIF($5, '')::uuid,
		        $6, $7, $8, $9, $10::jsonb)`
	_, err = r.db.ExecContext(ctx, query,
		job.ID, job.TenantID, nullString(job.RequestID), job.CallRecordID, job.ModelID,
		job.Language, StatusQueued, job.SourceSHA256, job.SourceBytes, string(payload))
	if err != nil {
		return fmt.Errorf("insert sandbox job: %w", err)
	}
	return nil
}

const jobSelect = `
	SELECT id::text, tenant_id::text, COALESCE(request_id, ''),
	       COALESCE(call_record_id::text, ''), COALESCE(model_id::text, ''),
	       language, status, source_sha256, source_bytes,
	       payload, COALESCE(result::text, ''), COALESCE(error, ''), attempts,
	       created_at, started_at, finished_at
	FROM sandbox_jobs`

func scanJob(scan func(dest ...any) error) (*JobRecord, error) {
	var j JobRecord
	var payload, result string
	if err := scan(&j.ID, &j.TenantID, &j.RequestID, &j.CallRecordID, &j.ModelID,
		&j.Language, &j.Status, &j.SourceSHA256, &j.SourceBytes,
		&payload, &result, &j.Error, &j.Attempts,
		&j.CreatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
		return nil, err
	}
	var in jobPayload
	if err := json.Unmarshal([]byte(payload), &in); err != nil {
		return nil, fmt.Errorf("decode sandbox payload: %w", err)
	}
	j.Source = in.Source
	if result != "" {
		j.Result = json.RawMessage(result)
	}
	return &j, nil
}

// Get 按任务 ID 读取（供 Worker 使用）；调用方应校验 tenant_id 与任务一致。
func (r *JobRepo) Get(ctx context.Context, id string) (*JobRecord, error) {
	row := r.db.QueryRowContext(ctx, jobSelect+` WHERE id = $1::uuid`, id)
	j, err := scanJob(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get sandbox job: %w", err)
	}
	return j, nil
}

// MarkRunning 将作业置为 running 并累加 attempt；只有 queued/running 可转换。
func (r *JobRepo) MarkRunning(ctx context.Context, id string, attempt int) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE sandbox_jobs SET status = 'running', attempts = $2, started_at = COALESCE(started_at, NOW()),
		       finished_at = NULL, error = ''
		WHERE id = $1::uuid AND status IN ('queued','running')`, id, attempt)
	if err != nil {
		return fmt.Errorf("mark sandbox job running: %w", err)
	}
	return nil
}

// Finish 回填终态与结构化结果。status 必须是 types.go 中的终态常量。
func (r *JobRepo) Finish(ctx context.Context, id, status string, result json.RawMessage, errText string) error {
	if result == nil {
		result = json.RawMessage(`{}`)
	}
	_, err := r.db.ExecContext(ctx, `
		UPDATE sandbox_jobs SET status = $2, result = $3::jsonb, error = $4, finished_at = NOW()
		WHERE id = $1::uuid`, id, status, string(result), nullString(errText))
	if err != nil {
		return fmt.Errorf("finish sandbox job: %w", err)
	}
	return nil
}

// List 按租户返回作业摘要（不含源码）。
func (r *JobRepo) List(ctx context.Context, f JobFilter) ([]JobRecord, error) {
	if f.TenantID == "" {
		return nil, fmt.Errorf("tenant_id is required for sandbox job list")
	}
	conds := []string{"tenant_id = $1::uuid"}
	args := []any{f.TenantID}
	if f.Status != "" {
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)+1))
		args = append(args, f.Status)
	}
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	args = append(args, limit, f.Offset)
	query := jobSelect + ` WHERE ` + strings.Join(conds, " AND ") +
		fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list sandbox jobs: %w", err)
	}
	defer rows.Close()
	out := make([]JobRecord, 0)
	for rows.Next() {
		j, err := scanJob(rows.Scan)
		if err != nil {
			return nil, err
		}
		j.Source = "" // 绝不在管理 API 中回显不可信源码
		out = append(out, *j)
	}
	return out, rows.Err()
}
