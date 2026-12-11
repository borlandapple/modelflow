// Package handler 提供 Quality 模块的管理后台 API（TASK-P08-009）。
package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/quality/repository"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
)

// Handler 处理 /api/v1/quality/results、/history、/stats、/profiles。
type Handler struct {
	results  *repository.QualityResultRepo
	history  *repository.ModelHistoryRepo
	profiles *repository.ProfileRepo
}

func NewHandler(results *repository.QualityResultRepo, history *repository.ModelHistoryRepo,
	profiles ...*repository.ProfileRepo) *Handler {
	h := &Handler{results: results, history: history}
	if len(profiles) > 0 {
		h.profiles = profiles[0]
	}
	return h
}

// parseResultFilter 解析质量结果列表/计数的公共过滤条件（P2-3）。
func parseResultFilter(r *http.Request) (repository.ResultFilter, error) {
	q := r.URL.Query()
	f := repository.ResultFilter{
		RequestID: q.Get("request_id"),
		ModelID:   q.Get("model_id"),
	}
	if !validate.IsUUID(f.ModelID) {
		return f, apperrors.New(apperrors.ErrInvalidParam, "model_id must be a UUID", nil)
	}
	if v := q.Get("passed"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return f, apperrors.New(apperrors.ErrInvalidParam, "invalid passed", nil)
		}
		f.Passed = &b
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, apperrors.New(apperrors.ErrInvalidParam, "invalid limit", nil)
		}
		f.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return f, apperrors.New(apperrors.ErrInvalidParam, "invalid offset", nil)
		}
		f.Offset = n
	}
	return f, nil
}

// ListResults 处理 GET /api/v1/quality/results
// （filter: request_id〔TEXT 或 UUID〕、model_id、passed、limit、offset）。
func (h *Handler) ListResults(w http.ResponseWriter, r *http.Request) {
	f, err := parseResultFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	records, err := h.results.List(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	// Count 忽略 limit/offset（where 不含），传入完整 filter 不影响口径。
	total, err := h.results.Count(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.SuccessList(w, records, total)
}

// CountResults 处理 GET /api/v1/quality/results/count —— 与 ListResults 同过滤口径总数（兼容保留）。
func (h *Handler) CountResults(w http.ResponseWriter, r *http.Request) {
	f, err := parseResultFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	n, err := h.results.Count(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]int64{"count": n})
}

// GetHistory 处理 GET /api/v1/quality/history?model_id=xxx —— 聚合 + 最近明细。
func (h *Handler) GetHistory(w http.ResponseWriter, r *http.Request) {
	modelID := r.URL.Query().Get("model_id")
	if modelID == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model_id is required", nil))
		return
	}
	if !validate.IsUUID(modelID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model_id must be a UUID", nil))
		return
	}
	agg, err := h.results.AggregateByModel(r.Context(), modelID, repository.HistoryWindow)
	if err != nil {
		response.Fail(w, err)
		return
	}
	recent, err := h.results.List(r.Context(), repository.ResultFilter{ModelID: modelID, Limit: 20})
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]any{
		"aggregate": agg,
		"recent":    recent,
	})
}

// GetStats 处理 GET /api/v1/quality/stats —— 近 30 天全模型概览。
func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.results.Stats(r.Context())
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, stats)
}

// resolveTenant 统一解析目标租户：普通主体只能操作自己租户，显式指定他人租户
// 需要 tenant:switch 权限（由 ResolveTenant 校验并直接返回 403）。空串仅未认证 dev 冒烟命中。
func (h *Handler) resolveTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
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

// ListProfiles 处理 GET /api/v1/quality/profiles（P1-3）。
// 目标租户由 ResolveTenant 统一解析；管理端跨租户查询须持 tenant:switch。
func (h *Handler) ListProfiles(w http.ResponseWriter, r *http.Request) {
	if h.profiles == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "quality profiles unavailable", nil))
		return
	}
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := repository.ProfileFilter{
		TenantID:   tenantID,
		ModelID:    q.Get("model_id"),
		TaskType:   q.Get("task_type"),
		Complexity: q.Get("complexity"),
	}
	if !validate.IsUUID(f.TenantID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "tenant_id must be a UUID", nil))
		return
	}
	if f.ModelID != "" && !validate.IsUUID(f.ModelID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model_id must be a UUID", nil))
		return
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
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
	profiles, err := h.profiles.List(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, profiles)
}

// RefreshProfile 处理 POST /api/v1/quality/profiles/refresh（P1-3）。
// 支持 JSON body 与 query 两种传参；用于回填历史样本或管理员主动重算。
func (h *Handler) RefreshProfile(w http.ResponseWriter, r *http.Request) {
	if h.profiles == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "quality profiles unavailable", nil))
		return
	}
	var in struct {
		TenantID   string `json:"tenant_id"`
		ModelID    string `json:"model_id"`
		TaskType   string `json:"task_type"`
		Complexity string `json:"complexity"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in)
	}
	// 目标租户必须由 ResolveTenant 解析：忽略 body/query 的裸 tenant_id，
	// 防止低权主体通过请求参数把重算写到其他租户。
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	in.TenantID = tenantID
	q := r.URL.Query()
	if in.ModelID == "" {
		in.ModelID = q.Get("model_id")
	}
	if in.TaskType == "" {
		in.TaskType = q.Get("task_type")
	}
	if in.Complexity == "" {
		in.Complexity = q.Get("complexity")
	}
	if !validate.IsUUID(in.TenantID) || !validate.IsUUID(in.ModelID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "tenant_id/model_id must be UUIDs", nil))
		return
	}
	if in.TaskType == "" {
		in.TaskType = "general"
	}
	p, err := h.profiles.Refresh(r.Context(), in.TenantID, in.ModelID, in.TaskType, in.Complexity)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, p)
}

// UpdateProfileWeights 处理 PUT /api/v1/quality/profiles/weights（P1-3）。
// 管理员覆盖某模型/任务类型的六维权重；画像刷新不会覆盖管理员权重。
func (h *Handler) UpdateProfileWeights(w http.ResponseWriter, r *http.Request) {
	if h.profiles == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "quality profiles unavailable", nil))
		return
	}
	var in struct {
		TenantID         string             `json:"tenant_id"`
		ModelID          string             `json:"model_id"`
		TaskType         string             `json:"task_type"`
		Complexity       string             `json:"complexity"`
		DimensionWeights map[string]float64 `json:"dimension_weights"`
	}
	if r.Body == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "JSON body required", nil))
		return
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid JSON body", nil))
		return
	}
	// 权重写入是跨租户影响面最大的操作：租户一律由 ResolveTenant 决定，忽略 body 传入值。
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	in.TenantID = tenantID
	if !validate.IsUUID(in.TenantID) || !validate.IsUUID(in.ModelID) || len(in.DimensionWeights) == 0 {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam,
			"tenant_id/model_id/dimension_weights are required", nil))
		return
	}
	if in.TaskType == "" {
		in.TaskType = "general"
	}
	p, err := h.profiles.UpdateWeights(r.Context(), in.TenantID, in.ModelID,
		in.TaskType, in.Complexity, in.DimensionWeights)
	if err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, err.Error(), nil))
		return
	}
	response.Success(w, p)
}
