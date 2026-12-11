// Package handler 提供审计日志的只读管理 API。
package handler

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/modelflow/modelflow/internal/audit/repository"
	"github.com/modelflow/modelflow/internal/audit/service"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
)

// Handler 处理 /api/v1/audit/* 查询端点。
type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler { return &Handler{svc: svc} }

// List 处理 GET /api/v1/audit/logs。
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	tenantID, err := h.scopeTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	q, err := parseQuery(r, tenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	items, err := h.svc.List(r.Context(), q)
	if err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "failed to list audit logs", err))
		return
	}
	total, err := h.svc.Count(r.Context(), q)
	if err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "failed to count audit logs", err))
		return
	}
	response.Success(w, map[string]any{
		"items": items, "total": total, "limit": q.Limit, "offset": q.Offset,
	})
}

// Detail 处理 GET /api/v1/audit/logs/{id}，附带完整性校验结果。
func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	e, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "audit log not found", err))
		return
	}
	tenantID, scopeErr := h.scopeTenant(r)
	if scopeErr != nil {
		response.Fail(w, scopeErr)
		return
	}
	if tenantID != "" && e.TenantID != tenantID {
		response.Fail(w, apperrors.New(apperrors.ErrForbidden, "audit log belongs to another tenant", nil))
		return
	}
	valid, _ := h.svc.Verify(r.Context(), id)
	response.Success(w, map[string]any{"item": e, "integrity_valid": valid})
}

// Stats 处理 GET /api/v1/audit/stats（近 24 小时按事件码聚合）。
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	tenantID, err := h.scopeTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	stats, err := h.svc.Stats(r.Context(), tenantID)
	if err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "failed to load audit stats", err))
		return
	}
	response.Success(w, stats)
}

// Export 处理 POST /api/v1/audit/export（同步 CSV，最多 2000 行；导出行为本身会被审计）。
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	tenantID, err := h.scopeTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	q := repository.Query{TenantID: tenantID, Limit: repository.MaxExportLimit, Export: true}
	if v := r.URL.Query().Get("from"); v != "" {
		t, e := time.Parse(time.RFC3339, v)
		if e != nil {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid from timestamp", e))
			return
		}
		q.From = &t
	}
	if v := r.URL.Query().Get("to"); v != "" {
		t, e := time.Parse(time.RFC3339, v)
		if e != nil {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid to timestamp", e))
			return
		}
		q.To = &t
	}
	items, err := h.svc.List(r.Context(), q)
	if err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "failed to export audit logs", err))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="modelflow-audit.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "occurred_at", "tenant_id", "actor_type", "actor_user_id", "event_code", "severity", "result", "resource_type", "resource_id", "request_id", "source_ip", "description"})
	for _, e := range items {
		_ = cw.Write([]string{
			e.ID, e.OccurredAt, e.TenantID, e.ActorType, e.ActorUserID,
			e.EventCode, e.Severity, e.Result, e.ResourceType, e.ResourceID,
			e.RequestID, e.SourceIP, e.Description,
		})
	}
	cw.Flush()
}

// scopeTenant 用统一的租户解析（含 tenant:switch 校验）；平台管理员可用 ?all=true 查看全局。
func (h *Handler) scopeTenant(r *http.Request) (string, error) {
	if r.URL.Query().Get("all") == "true" {
		if a := gwmw.AuthContextFromContext(r.Context()); a != nil && atypes.IsPlatformAdmin(a.Permissions) {
			return "", nil
		}
		return "", apperrors.New(apperrors.ErrForbidden, "platform admin required for global audit view", nil)
	}
	return gwmw.ResolveTenant(r)
}

func parseQuery(r *http.Request, tenantID string) (repository.Query, error) {
	q := repository.Query{TenantID: tenantID}
	v := r.URL.Query()
	q.EventCode = v.Get("event_code")
	q.Category = v.Get("category")
	q.Severity = v.Get("severity")
	q.Result = v.Get("result")
	q.ActorID = v.Get("actor_id")
	q.RequestID = v.Get("request_id")
	q.TraceID = v.Get("trace_id")
	q.ResourceID = v.Get("resource_id")
	q.Search = v.Get("search")
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return q, apperrors.New(apperrors.ErrInvalidParam, "invalid limit", nil)
		}
		q.Limit = n
	}
	if s := v.Get("offset"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return q, apperrors.New(apperrors.ErrInvalidParam, "invalid offset", nil)
		}
		q.Offset = n
	}
	for key, dst := range map[string]**time.Time{"from": &q.From, "to": &q.To} {
		if s := v.Get(key); s != "" {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return q, apperrors.New(apperrors.ErrInvalidParam, "invalid "+key+" timestamp", err)
			}
			*dst = &t
		}
	}
	return q, nil
}
