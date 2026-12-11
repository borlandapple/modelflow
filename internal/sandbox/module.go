// Package sandbox 的 HTTP 管理接口只暴露作业摘要，不返回源码，
// 也不提供"同步执行代码"的入口——执行权限仅属于独立 Worker。
package sandbox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/modelflow/modelflow/internal/database"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/sandbox/repository"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
)

type Module struct {
	repo    *repository.JobRepo
	manager *Manager
}

func NewModule(db *database.DB, manager *Manager) (*Module, error) {
	if db == nil {
		return nil, fmt.Errorf("sandbox module requires a database")
	}
	return &Module{repo: repository.NewJobRepo(db), manager: manager}, nil
}

func (m *Module) Manager() *Manager { return m.manager }

func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/sandbox/jobs", http.HandlerFunc(m.listJobs))
	mux.Handle("GET /api/v1/sandbox/jobs/{id}", http.HandlerFunc(m.getJob))
}

func (m *Module) listJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	// 目标租户必须由 ResolveTenant 统一解析：普通主体只能看自己租户，
	// 显式传他人 tenant_id 时需要 tenant:switch 权限，否则 ResolveTenant 直接 403。
	tenantID, ok := m.resolveTenant(w, r)
	if !ok {
		return
	}
	if !validate.IsUUID(tenantID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "tenant_id must be a UUID", nil))
		return
	}
	f := repository.JobFilter{TenantID: tenantID, Status: q.Get("status")}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid limit", nil))
			return
		}
		f.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid offset", nil))
			return
		}
		f.Offset = n
	}
	jobs, err := m.repo.List(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, jobs)
}

func (m *Module) resolveTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return "", false
	}
	if tenantID == "" {
		tenantID = repository.DevTenantID
	}
	return tenantID, true
}

func (m *Module) getJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "job id must be a UUID", nil))
		return
	}
	tenantID, ok := m.resolveTenant(w, r)
	if !ok {
		return
	}
	job, err := m.repo.Get(r.Context(), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if job == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "sandbox job not found", nil))
		return
	}
	// 归属校验：仅目标租户自己的作业可见。用 404 而非 403，避免泄露作业存在性。
	if job.TenantID != tenantID {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "sandbox job not found", nil))
		return
	}
	// 源码与内部字段即使 Get 返回也不外泄。
	job.Source = ""
	job.SourceSHA256 = ""
	var safe struct {
		ID          string          `json:"id"`
		TenantID    string          `json:"tenant_id"`
		RequestID   string          `json:"request_id,omitempty"`
		Language    string          `json:"language"`
		Status      string          `json:"status"`
		SourceBytes int             `json:"source_bytes"`
		Result      json.RawMessage `json:"result,omitempty"`
		Error       string          `json:"error,omitempty"`
		Attempts    int             `json:"attempts"`
		CreatedAt   string          `json:"created_at"`
		StartedAt   *string         `json:"started_at,omitempty"`
		FinishedAt  *string         `json:"finished_at,omitempty"`
	}
	safe.ID, safe.TenantID, safe.RequestID = job.ID, job.TenantID, job.RequestID
	safe.Language, safe.Status, safe.SourceBytes = job.Language, job.Status, job.SourceBytes
	safe.Result, safe.Error, safe.Attempts = job.Result, job.Error, job.Attempts
	safe.CreatedAt = job.CreatedAt.String()
	if job.StartedAt != nil {
		v := job.StartedAt.String()
		safe.StartedAt = &v
	}
	if job.FinishedAt != nil {
		v := job.FinishedAt.String()
		safe.FinishedAt = &v
	}
	response.Success(w, safe)
}
