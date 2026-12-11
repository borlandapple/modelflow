// Package handler 提供 Router 模块的管理后台 API（TASK-P07-011）。
package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/observability/metrics"
	"github.com/modelflow/modelflow/internal/router/repository"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
)

// Handler 处理 /api/v1/routing/decisions 与 /api/v1/routing/strategies。
type Handler struct {
	decisions  *repository.DecisionRepo
	strategies *repository.StrategyRepo
	privacy    *repository.PrivacyRepo
	versions   *repository.StrategyVersionRepo
	feedback   *repository.FeedbackRepo
	// onStrategyUpdate 用于使 RoutingService 的策略缓存失效。
	onStrategyUpdate func()
}

func NewHandler(decisions *repository.DecisionRepo, strategies *repository.StrategyRepo,
	onStrategyUpdate func(), privacy *repository.PrivacyRepo, versions *repository.StrategyVersionRepo,
	feedback *repository.FeedbackRepo,
) *Handler {
	return &Handler{decisions: decisions, strategies: strategies, privacy: privacy,
		versions: versions, feedback: feedback, onStrategyUpdate: onStrategyUpdate}
}

// parseDecisionFilter 解析决策列表/计数的公共过滤条件（P2-3：统一 List 与 Count 口径）。
// 安全修复：注入认证主体的租户边界，避免跨租户读取含 prompt_summary 的决策日志。
func parseDecisionFilter(r *http.Request) (repository.DecisionFilter, error) {
	q := r.URL.Query()
	f := repository.DecisionFilter{
		RequestRecordID: q.Get("request_record_id"),
		RequestID:       q.Get("request_id"),
		ModelID:         q.Get("model_id"),
		Complexity:      q.Get("complexity"),
	}
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		return f, err
	}
	f.TenantID = tenantID
	if !validate.IsUUID(f.RequestRecordID) {
		return f, apperrors.New(apperrors.ErrInvalidParam, "request_record_id must be a UUID", nil)
	}
	if !validate.IsUUID(f.ModelID) {
		return f, apperrors.New(apperrors.ErrInvalidParam, "model_id must be a UUID", nil)
	}
	if v := q.Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return f, apperrors.New(apperrors.ErrInvalidParam, "invalid from, expected RFC3339", nil)
		}
		f.From = &t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return f, apperrors.New(apperrors.ErrInvalidParam, "invalid to, expected RFC3339", nil)
		}
		f.To = &t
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

// ListDecisions 处理 GET /api/v1/routing/decisions
// （filter: request_record_id / model_id / from / to / limit / offset）。
func (h *Handler) ListDecisions(w http.ResponseWriter, r *http.Request) {
	f, err := parseDecisionFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	decisions, err := h.decisions.List(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	total, err := h.decisions.Count(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.SuccessList(w, decisions, total)
}

// CountDecisions 处理 GET /api/v1/routing/decisions/count —— 与 List 同过滤口径的总数（兼容保留）。
func (h *Handler) CountDecisions(w http.ResponseWriter, r *http.Request) {
	f, err := parseDecisionFilter(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	n, err := h.decisions.Count(r.Context(), f)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]int64{"count": n})
}

// GetDecision 处理 GET /api/v1/routing/decisions/{id}。
func (h *Handler) GetDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "decision id must be a UUID", nil))
		return
	}
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	d, err := h.decisions.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if d == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "routing decision not found", nil))
		return
	}
	response.Success(w, d)
}

// correctionBody 是人工纠正信号的上报请求体。
type correctionBody struct {
	CorrectionType   string `json:"correction_type"`
	OriginalModelID  string `json:"original_model_id,omitempty"`
	CorrectedModelID string `json:"corrected_model_id,omitempty"`
	Complexity       string `json:"complexity,omitempty"`
	Source           string `json:"source,omitempty"`
	Note             string `json:"note,omitempty"`
}

var validCorrectionSources = map[string]bool{
	"user": true, "admin": true, "quality": true, "application": true,
}

// SubmitCorrection 处理 POST /api/v1/routing/decisions/{id}/correction。
// 调用方（聊天 UI / 管理后台）在用户切换模型、重提请求或标记误判时上报。
func (h *Handler) SubmitCorrection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "decision id must be a UUID", nil))
		return
	}
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	decision, err := h.decisions.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if decision == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "routing decision not found", nil))
		return
	}

	var body correctionBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid correction body", nil))
		return
	}
	if !repository.IsValidCorrectionType(body.CorrectionType) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam,
			"correction_type must be model_switch/request_retry/prompt_change/manual_review", nil))
		return
	}
	if body.Source == "" {
		body.Source = "user"
	}
	if !validCorrectionSources[body.Source] {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid correction source", nil))
		return
	}
	for name, v := range map[string]string{
		"original_model_id": body.OriginalModelID, "corrected_model_id": body.CorrectedModelID,
	} {
		if v != "" && !validate.IsUUID(v) {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, name+" must be a UUID", nil))
			return
		}
	}
	complexity := body.Complexity
	if complexity == "" {
		complexity = string(decision.Complexity)
	}
	original := body.OriginalModelID
	if original == "" {
		original = decision.SelectedModelID
	}
	fb := &rtypes.DecisionFeedback{
		DecisionID:       id,
		TenantID:         tenantID,
		CorrectionType:   body.CorrectionType,
		OriginalModelID:  original,
		CorrectedModelID: body.CorrectedModelID,
		Complexity:       complexity,
		Source:           body.Source,
		Note:             body.Note,
	}
	if _, err := h.feedback.Insert(r.Context(), fb); err != nil {
		response.Fail(w, err)
		return
	}
	metrics.RoutingCorrectionsTotal.With(complexity, body.CorrectionType).Inc()
	response.Success(w, fb)
}

// CorrectionRates 处理 GET /api/v1/routing/decisions/corrections。
// 按复杂度分桶返回纠正率，并给出总体汇总；仅 model_switch/request_retry 计入误判。
func (h *Handler) CorrectionRates(w http.ResponseWriter, r *http.Request) {
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	q := r.URL.Query()
	var from, to *time.Time
	if v := q.Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid from, expected RFC3339", nil))
			return
		}
		from = &t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid to, expected RFC3339", nil))
			return
		}
		to = &t
	}
	rows, err := h.feedback.CorrectionRates(r.Context(), tenantID, from, to)
	if err != nil {
		response.Fail(w, err)
		return
	}
	var totalDecisions, totalCorrections int64
	for _, row := range rows {
		totalDecisions += row.Decisions
		totalCorrections += row.Corrections
	}
	rate := 0.0
	if totalDecisions > 0 {
		rate = float64(totalCorrections) / float64(totalDecisions)
	}
	response.Success(w, map[string]any{
		"rows":              rows,
		"total_decisions":   totalDecisions,
		"total_corrections": totalCorrections,
		"rate":              rate,
	})
}

// ListStrategies 处理 GET /api/v1/routing/strategies。
func (h *Handler) ListStrategies(w http.ResponseWriter, r *http.Request) {
	strategies, err := h.strategies.List(r.Context())
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, strategies)
}

// strategyUpdateBody 是 PUT 请求体；缺省字段沿用当前生效策略。
type strategyUpdateBody struct {
	Enabled              *bool                   `json:"enabled"`
	Weights              *rtypes.StrategyWeights `json:"weights"`
	ExpectedOutputTokens map[string]int          `json:"expected_output_tokens"`
	QualityScores        map[string]float64      `json:"quality_scores"`
	LatencyColdStartMs   *int64                  `json:"latency_cold_start_ms"`
	MaxCandidates        *int                    `json:"max_candidates"`
	Note                 string                  `json:"note,omitempty"` // P1-5 draft 备注
}

// mergeStrategyUpdate 把 PUT 的部分字段合并到基线策略，并做字段级校验。
func (h *Handler) mergeStrategyUpdate(ctx context.Context, id string, body strategyUpdateBody) (*rtypes.Strategy, error) {
	current, err := h.strategies.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "routing strategy not found", nil)
	}

	merged := *current
	merged.ID = id
	if body.Enabled != nil {
		merged.Enabled = *body.Enabled
	}
	if body.Weights != nil {
		merged.Weights = *body.Weights
	}
	if body.ExpectedOutputTokens != nil {
		merged.ExpectedOutputTokens = body.ExpectedOutputTokens
	}
	if body.QualityScores != nil {
		merged.QualityScores = body.QualityScores
	}
	if body.LatencyColdStartMs != nil {
		merged.LatencyColdStartMs = *body.LatencyColdStartMs
	}
	if body.MaxCandidates != nil {
		if *body.MaxCandidates < 1 || *body.MaxCandidates > 10 {
			return nil, apperrors.New(apperrors.ErrInvalidParam, "max_candidates must be between 1 and 10", nil)
		}
		merged.MaxCandidates = *body.MaxCandidates
	}
	// 四级复杂度：确保 trivial 有默认值，避免老策略缺 key 回退到 500。
	if _, ok := merged.ExpectedOutputTokens[string(rtypes.ComplexityTrivial)]; !ok {
		if merged.ExpectedOutputTokens == nil {
			merged.ExpectedOutputTokens = map[string]int{}
		}
		merged.ExpectedOutputTokens[string(rtypes.ComplexityTrivial)] = rtypes.DefaultTrivialOutputTokens
	}
	return &merged, nil
}

// UpdateStrategy 处理 PUT /api/v1/routing/strategies/{id}（P1-5 阶段一：生成 draft）。
// 修改不会立即生效；需 POST .../publish 发布后才影响路由决策。
func (h *Handler) UpdateStrategy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "strategy id must be a UUID", nil))
		return
	}

	var body strategyUpdateBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}

	merged, err := h.mergeStrategyUpdate(r.Context(), id, body)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if h.versions == nil {
		response.Fail(w, apperrors.New(apperrors.ErrRoutingDisabled, "strategy versioning unavailable", nil))
		return
	}
	draft, err := h.versions.CreateDraft(r.Context(), id, merged, body.Note, "")
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, draft)
}

// ListStrategyVersions 处理 GET /api/v1/routing/strategies/{id}/versions。
func (h *Handler) ListStrategyVersions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "strategy id must be a UUID", nil))
		return
	}
	if h.versions == nil {
		response.Fail(w, apperrors.New(apperrors.ErrRoutingDisabled, "strategy versioning unavailable", nil))
		return
	}
	versions, err := h.versions.List(r.Context(), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, versions)
}

// PublishStrategy 处理 POST /api/v1/routing/strategies/{id}/publish。
// 请求体 {"version": N}；省略 version 时发布最新 draft。发布历史版本即为回滚。
func (h *Handler) PublishStrategy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "strategy id must be a UUID", nil))
		return
	}
	if h.versions == nil {
		response.Fail(w, apperrors.New(apperrors.ErrRoutingDisabled, "strategy versioning unavailable", nil))
		return
	}

	var body struct {
		Version *int `json:"version"`
	}
	// 空 body 合法（发布最新 draft）。
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err.Error() != "EOF" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}

	version := 0
	if body.Version != nil {
		version = *body.Version
	} else {
		versions, err := h.versions.List(r.Context(), id)
		if err != nil {
			response.Fail(w, err)
			return
		}
		for _, v := range versions {
			if v.Status == "draft" {
				version = v.Version
				break // List 按版本倒序，首个 draft 即最新
			}
		}
		if version == 0 {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "no draft version to publish", nil))
			return
		}
	}

	active, err := h.versions.Publish(r.Context(), id, version, "")
	if err != nil {
		response.Fail(w, err)
		return
	}
	if h.onStrategyUpdate != nil {
		h.onStrategyUpdate() // 发布后立即使路由缓存失效
	}
	response.Success(w, active)
}

// assertPrivacyTenant 校验 body 里声明的租户是否与请求解析出的目标租户一致（安全修复）。
// ResolveTenant 已统一处理 ?tenant_id= 的 tenant:switch 权限；body 租户与之冲突即拒绝，
// 避免普通租户用户通过 PUT body 篡改他租户的 allow_cloud。
func assertPrivacyTenant(r *http.Request, bodyTenantID string) (string, error) {
	allowed, err := gwmw.ResolveTenant(r)
	if err != nil {
		return "", err
	}
	if bodyTenantID != "" && allowed != "" && bodyTenantID != allowed {
		return "", apperrors.New(apperrors.ErrForbidden, "cannot access another tenant's privacy settings", nil)
	}
	if allowed != "" {
		return allowed, nil
	}
	return bodyTenantID, nil // 未认证 dev 场景沿用 body
}

// GetPrivacy 处理 GET /api/v1/routing/privacy?tenant_id=...：读取租户云端模型开关（P1-4）。
func (h *Handler) GetPrivacy(w http.ResponseWriter, r *http.Request) {
	// ResolveTenant 已校验 ?tenant_id= 的 tenant:switch 权限，普通用户无法指定他租户。
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if h.privacy == nil || tenantID == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "tenant_id is required", nil))
		return
	}
	if !validate.IsUUID(tenantID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "tenant_id must be a UUID", nil))
		return
	}
	settings, err := h.privacy.Get(r.Context(), tenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, settings)
}

// UpdatePrivacy 处理 PUT /api/v1/routing/privacy：设置租户 allow_cloud（P1-4）。
func (h *Handler) UpdatePrivacy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TenantID   string `json:"tenant_id"`
		AllowCloud *bool  `json:"allow_cloud"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}
	if !validate.IsUUID(body.TenantID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "tenant_id must be a UUID", nil))
		return
	}
	if body.AllowCloud == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "allow_cloud is required", nil))
		return
	}
	if h.privacy == nil {
		response.Fail(w, apperrors.New(apperrors.ErrRoutingDisabled, "privacy settings unavailable", nil))
		return
	}
	tenantID, err := assertPrivacyTenant(r, body.TenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	settings, err := h.privacy.Upsert(r.Context(), tenantID, *body.AllowCloud)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, settings)
}
