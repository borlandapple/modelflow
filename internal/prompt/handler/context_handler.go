package handler

import (
	"net/http"

	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	ctxengine "github.com/modelflow/modelflow/internal/prompt/context"
	"github.com/modelflow/modelflow/internal/prompt/service"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
)

// ContextHandler 处理上下文压缩相关管理请求。
type ContextHandler struct {
	svc *service.ContextService
}

// NewContextHandler 创建上下文压缩 Handler。
func NewContextHandler(svc *service.ContextService) *ContextHandler {
	return &ContextHandler{svc: svc}
}

// compressRequest 是压缩测试接口的请求体。
type compressRequest struct {
	RequestID        string                   `json:"request_id"`
	TenantID         string                   `json:"tenant_id"`
	ModelID          string                   `json:"model_id"`
	ContextWindow    int64                    `json:"context_window"`
	MaxOutputTokens  int64                    `json:"max_output_tokens"`
	SystemPrompt     string                   `json:"system_prompt"`
	DeveloperPrompt  string                   `json:"developer_prompt"`
	ToolsJSON        string                   `json:"tools_json"`
	CurrentUserInput string                   `json:"current_user_input"`
	History          []ctxengine.MessageEntry `json:"history"`
	Policy           *ctxengine.TriggerPolicy `json:"policy,omitempty"`
}

// Compress 处理 POST /api/v1/prompts/context/compress。
func (h *ContextHandler) Compress(w http.ResponseWriter, r *http.Request) {
	var body compressRequest
	if err := decodeJSON(w, r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	if body.ContextWindow <= 0 {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "context_window must be positive", nil))
		return
	}
	if body.Policy != nil {
		if err := validatePolicy(*body.Policy); err != nil {
			response.Fail(w, err)
			return
		}
	}

	// 租户以认证主体为准（跨租户需 tenant:switch）
	if tenant, err := gwmw.ResolveTenant(r); err != nil {
		response.Fail(w, err)
		return
	} else if tenant != "" {
		body.TenantID = tenant
	}

	result, err := h.svc.Compress(r.Context(), ctxengine.PipelineInput{
		RequestID:        body.RequestID,
		TenantID:         body.TenantID,
		ModelID:          body.ModelID,
		ContextWindow:    body.ContextWindow,
		MaxOutputTokens:  body.MaxOutputTokens,
		SystemPrompt:     body.SystemPrompt,
		DeveloperPrompt:  body.DeveloperPrompt,
		ToolsJSON:        body.ToolsJSON,
		CurrentUserInput: body.CurrentUserInput,
		History:          body.History,
		PolicyOverride:   body.Policy,
	})
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, result)
}

// GetCompression 处理 GET /api/v1/prompts/context/compressions/{id}。
func (h *ContextHandler) GetCompression(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidRe.MatchString(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid compression id", nil))
		return
	}

	detail, err := h.svc.Get(r.Context(), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	// 安全修复：快照含压缩前的原始 prompt，必须校验归属租户。
	if detail != nil && detail.Run != nil {
		tenant, err := gwmw.ResolveTenant(r)
		if err != nil {
			response.Fail(w, err)
			return
		}
		if tenant != "" && detail.Run.TenantID != tenant {
			response.Fail(w, apperrors.New(apperrors.ErrForbidden, "compression belongs to another tenant", nil))
			return
		}
	}
	response.Success(w, detail)
}

// validatePolicy 校验策略覆盖值的取值范围，避免非法配置进入 Pipeline。
func validatePolicy(p ctxengine.TriggerPolicy) error {
	if p.MaxContextUsageRatio <= 0 || p.MaxContextUsageRatio > 1 {
		return apperrors.New(apperrors.ErrInvalidParam, "max_context_usage_ratio must be in (0, 1]", nil)
	}
	if p.MaxSummaryBudgetRatio < 0 || p.MaxSummaryBudgetRatio > 1 {
		return apperrors.New(apperrors.ErrInvalidParam, "max_summary_budget_ratio must be in [0, 1]", nil)
	}
	if p.RecentMinTurns < 0 || p.RecentMaxTurns < p.RecentMinTurns {
		return apperrors.New(apperrors.ErrInvalidParam, "recent_min_turns/recent_max_turns is invalid", nil)
	}
	if p.MinHistoryTokens < 0 || p.MinExpectedSavingTokens < 0 || p.MinSafetyMarginTokens < 0 {
		return apperrors.New(apperrors.ErrInvalidParam, "token thresholds must not be negative", nil)
	}
	return nil
}
