// Package handler 提供 Cost 模块的管理后台 API。
package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/modelflow/modelflow/internal/cost/service"
	"github.com/modelflow/modelflow/internal/cost/types"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
)

// Handler 处理 /api/v1/models/{id}/prices、/api/v1/usage、/api/v1/costs。
type Handler struct {
	meter *service.Meter
}

// NewHandler 创建 Cost 管理处理器。
func NewHandler(meter *service.Meter) *Handler {
	return &Handler{meter: meter}
}

// ListPrices 处理 GET /api/v1/models/{id}/prices。
func (h *Handler) ListPrices(w http.ResponseWriter, r *http.Request) {
	modelID := r.PathValue("id")
	if !validate.IsUUID(modelID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model id must be a UUID", nil))
		return
	}
	prices, err := h.meter.Costs(r.Context(), modelID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, prices)
}

// CreatePrice 处理 POST /api/v1/models/{id}/prices。
func (h *Handler) CreatePrice(w http.ResponseWriter, r *http.Request) {
	modelID := r.PathValue("id")
	if !validate.IsUUID(modelID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model id must be a UUID", nil))
		return
	}

	var body types.PriceInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}
	values, err := types.ParsePriceInput(body)
	if err != nil {
		response.Fail(w, err)
		return
	}

	price, err := h.meter.CreatePriceWithValues(r.Context(), modelID, values)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Created(w, price)
}

// ListUsage 处理 GET /api/v1/usage。
func (h *Handler) ListUsage(w http.ResponseWriter, r *http.Request) {
	filter, err := parseFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	records, err := h.meter.Query(r.Context(), filter)
	if err != nil {
		response.Fail(w, err)
		return
	}
	// P2-3: return total in the same response; /count endpoint kept for compatibility.
	total, err := h.meter.CountUsage(r.Context(), filter)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.SuccessList(w, records, total)
}

// CountUsage 处理 GET /api/v1/usage/count —— 与 ListUsage 同过滤口径总数。
func (h *Handler) CountUsage(w http.ResponseWriter, r *http.Request) {
	filter, err := parseFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	n, err := h.meter.CountUsage(r.Context(), filter)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]int64{"count": n})
}

// GetCosts 处理 GET /api/v1/costs（按时间范围聚合费用）。
func (h *Handler) GetCosts(w http.ResponseWriter, r *http.Request) {
	filter, err := parseFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	summary, err := h.meter.Summarize(r.Context(), filter)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, summary)
}

// Trend 处理 GET /api/v1/costs/trend?granularity=hour|day&...（P09 Dashboard 趋势图）。
func (h *Handler) Trend(w http.ResponseWriter, r *http.Request) {
	filter, err := parseFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	granularity := r.URL.Query().Get("granularity")
	if granularity == "" {
		granularity = "hour"
	}
	if granularity != "hour" && granularity != "day" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "granularity must be hour or day", nil))
		return
	}
	buckets, err := h.meter.Trend(r.Context(), filter, granularity)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, buckets)
}

func parseFilter(r *http.Request) (types.UsageFilter, error) {
	q := r.URL.Query()

	modelID := q.Get("model_id")
	providerID := q.Get("provider_id")
	f := types.UsageFilter{}
	for _, c := range []struct{ name, val string }{
		{"model_id", modelID}, {"provider_id", providerID},
	} {
		if !validate.IsUUID(c.val) {
			return f, apperrors.New(apperrors.ErrInvalidParam, c.name+" must be a UUID", nil)
		}
	}
	// 租户从认证主体解析；跨租户需 tenant:switch（?tenant_id= 覆盖）
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		return f, err
	}
	f = types.UsageFilter{
		TenantID:   tenantID,
		ModelID:    modelID,
		ProviderID: providerID,
	}

	if v := q.Get("start_time"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return f, apperrors.New(apperrors.ErrInvalidParam, "invalid start_time, expected RFC3339", nil)
		}
		f.StartTime = &t
	}
	if v := q.Get("end_time"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return f, apperrors.New(apperrors.ErrInvalidParam, "invalid end_time, expected RFC3339", nil)
		}
		f.EndTime = &t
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
