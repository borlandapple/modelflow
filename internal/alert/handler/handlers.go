// Package handler 提供告警管理 API。
package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/modelflow/modelflow/internal/alert/repository"
	"github.com/modelflow/modelflow/internal/alert/service"
	atypes "github.com/modelflow/modelflow/internal/alert/types"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
)

// Handler 处理 /api/v1/alerts/rules 与 /api/v1/alerts/events。
type Handler struct {
	repo      *repository.AlertRepo
	evaluator *service.Evaluator
}

// devTenantID 仅用于未认证 dev 冒烟（AdminAuthEnforced=false）；认证主体租户恒非空。
const devTenantID = "00000000-0000-0000-0000-000000000001"

func NewHandler(repo *repository.AlertRepo, evaluator *service.Evaluator) *Handler {
	return &Handler{repo: repo, evaluator: evaluator}
}

// resolveTenant 统一解析目标租户：普通主体仅限自身租户，显式指定他人租户需 tenant:switch。
func (h *Handler) resolveTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return "", false
	}
	if tenantID == "" {
		tenantID = devTenantID
	}
	return tenantID, true
}

// ListRules 处理 GET /api/v1/alerts/rules。
func (h *Handler) ListRules(w http.ResponseWriter, r *http.Request) {
	tenantID := gwmw.TenantIDFromContext(r.Context())
	rules, err := h.repo.ListAllRules(r.Context(), tenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if rules == nil {
		rules = []*atypes.Rule{}
	}
	response.Success(w, map[string]any{"items": rules, "total": len(rules)})
}

// SaveRule 处理 POST /api/v1/alerts/rules（新建或更新）。
func (h *Handler) SaveRule(w http.ResponseWriter, r *http.Request) {
	var rule atypes.Rule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid body: "+err.Error(), nil))
		return
	}
	if rule.Name == "" || !rule.Kind.Valid() {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "name and valid kind required", nil))
		return
	}
	if rule.Threshold < 0 {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "threshold must be >= 0", nil))
		return
	}
	if rule.Webhooks == nil {
		rule.Webhooks = []string{}
	}
	if rule.WindowMinutes <= 0 {
		rule.WindowMinutes = 60
	}
	if rule.CooldownMinutes <= 0 {
		rule.CooldownMinutes = 60
	}
	// 目标租户由 ResolveTenant 决定，body 的 tenant_id 不再作数（系统级规则仅 seed/migration 管理）。
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	rule.TenantID = tenantID
	// 更新既有规则时校验归属：UpsertRule 的 ON CONFLICT 不更新 tenant_id，
	// 若不校验，攻击者可凭他租户规则 ID 覆盖其 Webhook/阈值（告警劫持）。
	if rule.ID != "" {
		owner, exists, err := h.repo.RuleOwner(r.Context(), rule.ID)
		if err != nil {
			response.Fail(w, err)
			return
		}
		if exists && owner != tenantID {
			response.Fail(w, apperrors.New(apperrors.ErrForbidden, "rule belongs to another tenant", nil))
			return
		}
	}
	if err := h.repo.UpsertRule(r.Context(), &rule); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, rule)
}

// DeleteRule 处理 DELETE /api/v1/alerts/rules/{id}。
func (h *Handler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "missing rule id", nil))
		return
	}
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteRule(r.Context(), id, tenantID); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]any{"deleted": id})
}

// ListEvents 处理 GET /api/v1/alerts/events。
func (h *Handler) ListEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	f := atypes.EventFilter{
		TenantID: tenantID,
		RuleID:   q.Get("rule_id"),
		Kind:     atypes.RuleKind(q.Get("kind")),
		Limit:    limit,
		Offset:   offset,
	}
	events, err := h.repo.ListEvents(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if events == nil {
		events = []*atypes.Event{}
	}
	response.Success(w, map[string]any{"items": events, "total": len(events)})
}

// EvaluateNow 处理 POST /api/v1/alerts/evaluate（手动触发一次评估）。
func (h *Handler) EvaluateNow(w http.ResponseWriter, r *http.Request) {
	if h.evaluator == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInternal, "evaluator disabled", nil))
		return
	}
	tenantID := gwmw.TenantIDFromContext(r.Context())
	if tenantID == "" {
		tenantID = "*" // 评估所有租户的规则
	}
	fired, err := h.evaluator.EvaluateNow(r.Context(), tenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]any{"fired": fired})
}
