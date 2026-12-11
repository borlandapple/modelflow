// Package handler 提供 Budget 模块的管理后台 API。
package handler

import (
	"encoding/json"
	"net/http"

	"github.com/modelflow/modelflow/internal/budget/service"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
)

// Handler 处理 /api/v1/budget。
type Handler struct {
	svc *service.BudgetService
}

// NewHandler 创建预算管理处理器。
func NewHandler(svc *service.BudgetService) *Handler {
	return &Handler{svc: svc}
}

// Get 处理 GET /api/v1/budget（当前租户预算状态）。
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}

	acc, err := h.svc.Get(r.Context(), tenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if acc == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "budget account not configured", nil))
		return
	}
	response.Success(w, acc)
}

// UpdateLimit 处理 PUT /api/v1/budget（修改预算上限）。
func (h *Handler) UpdateLimit(w http.ResponseWriter, r *http.Request) {
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}

	var body struct {
		MonthlyLimit float64 `json:"monthly_limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}

	acc, err := h.svc.UpdateLimit(r.Context(), tenantID, body.MonthlyLimit)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, acc)
}
