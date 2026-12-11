// Package handler 提供 Prompt 优化管理 API。
package handler

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"

	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/prompt/adapter"
	"github.com/modelflow/modelflow/internal/prompt/service"
	"github.com/modelflow/modelflow/internal/prompt/types"
	"github.com/modelflow/modelflow/internal/prompt/validator"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
)

// defaultMaxBodyBytes 是管理 API 请求体的默认上限（Prompt + 快照可能较大）。
// 生产由 Server.MaxRequestBody（MOMELFLOW_SERVER_MAX_REQUEST_BODY）统一注入。
const defaultMaxBodyBytes = 8 << 20

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Handler 处理 Prompt 相关管理请求。
type Handler struct {
	engine      *service.PromptEngine
	maxBodySize int64
}

// NewHandler 创建 Handler。maxBody 可选：由 Server.MaxRequestBody 统一注入；
// 缺省回退到 defaultMaxBodyBytes，兼容独立使用与单测。
func NewHandler(engine *service.PromptEngine, maxBody ...int64) *Handler {
	limit := int64(defaultMaxBodyBytes)
	if len(maxBody) > 0 && maxBody[0] > 0 {
		limit = maxBody[0]
	}
	return &Handler{engine: engine, maxBodySize: limit}
}

// Optimize 处理 POST /api/v1/prompts/optimize。
func (h *Handler) Optimize(w http.ResponseWriter, r *http.Request) {
	var req types.PromptRequest
	if err := h.decodeJSON(w, r, &req); err != nil {
		response.Fail(w, err)
		return
	}
	// 租户以认证主体为准（跨租户需 tenant:switch），覆盖请求体
	if tenant, err := gwmw.ResolveTenant(r); err != nil {
		response.Fail(w, err)
		return
	} else if tenant != "" {
		req.TenantID = tenant
	}

	result, err := h.engine.Optimize(r.Context(), &req)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, result)
}

// validateRequest 是验证接口的请求体。
type validateRequest struct {
	RequestID         string            `json:"request_id"`
	Messages          []types.Message   `json:"messages"`
	Tools             []json.RawMessage `json:"tools,omitempty"`
	OptimizedMessages []types.Message   `json:"optimized_messages"`
	Options           types.Options     `json:"options"`
	// 目标模型信息：用于适配后 Token 窗口与模型特有字段校验（均可选）。
	ProviderType           string `json:"provider_type,omitempty"`
	ModelID                string `json:"model_id,omitempty"`
	TargetStyle            string `json:"target_style,omitempty"`
	TargetMaxContextTokens int64  `json:"target_max_context_tokens,omitempty"`
	ReservedOutputTokens   int64  `json:"reserved_output_tokens,omitempty"`
}

// Validate 处理 POST /api/v1/prompts/validate。
func (h *Handler) Validate(w http.ResponseWriter, r *http.Request) {
	var body validateRequest
	if err := h.decodeJSON(w, r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	if body.Messages == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "messages is required", nil))
		return
	}
	if body.OptimizedMessages == nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "optimized_messages is required", nil))
		return
	}

	original := &types.PromptRequest{
		RequestID: body.RequestID,
		Messages:  body.Messages,
		Tools:     body.Tools,
		Options:   body.Options,
	}
	optimized := &types.OptimizedPrompt{OptimizedMessages: body.OptimizedMessages}

	// 未显式指定风格时按 Provider / 模型自动选型。
	style := body.TargetStyle
	if style == "" {
		style = string(adapter.DetectStyle(body.ProviderType, body.ModelID))
	}
	target := validator.Target{
		Model:                body.ModelID,
		Style:                style,
		MaxContextTokens:     body.TargetMaxContextTokens,
		ReservedOutputTokens: body.ReservedOutputTokens,
	}

	result, err := h.engine.Validate(r.Context(), optimized, original, target)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, result)
}

// GetOptimization 处理 GET /api/v1/prompts/optimizations/{id}。
func (h *Handler) GetOptimization(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidRe.MatchString(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid optimization id", nil))
		return
	}

	detail, err := h.engine.GetOptimization(r.Context(), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	// 安全修复：快照含原始 prompt 全文，必须校验归属租户。
	if detail != nil && detail.Run != nil {
		tenant, err := gwmw.ResolveTenant(r)
		if err != nil {
			response.Fail(w, err)
			return
		}
		if tenant != "" && detail.Run.TenantID != tenant {
			response.Fail(w, apperrors.New(apperrors.ErrForbidden, "optimization belongs to another tenant", nil))
			return
		}
	}
	response.Success(w, detail)
}

// GetRules 处理 GET /api/v1/prompts/rules（tenant 隔离）。
func (h *Handler) GetRules(w http.ResponseWriter, r *http.Request) {
	tenant, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, h.engine.RuleConfig(r.Context(), tenant))
}

// UpdateRules 处理 PUT /api/v1/prompts/rules（tenant 隔离，版本由后端自动生成/递增）。
func (h *Handler) UpdateRules(w http.ResponseWriter, r *http.Request) {
	tenant, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	var body types.RuleConfig
	if err := h.decodeJSON(w, r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	saved, err := h.engine.SaveRules(r.Context(), tenant, body)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, saved)
}

// ListOptimizations 处理 GET /api/v1/prompts/optimizations?limit=&offset=。
func (h *Handler) ListOptimizations(w http.ResponseWriter, r *http.Request) {
	limit, offset := 50, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid limit", nil))
			return
		}
		limit = n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid offset", nil))
			return
		}
		offset = n
	}
	records, err := h.engine.ListOptimizations(r.Context(), limit, offset)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, records)
}

func (h *Handler) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeJSONWithLimit(w, r, dst, h.maxBodySize)
}

// decodeJSON 供未持有 Handler 上限的辅助 handler（context/template）使用，
// 采用默认上限。主 Handler 用 decodeJSONWithLimit 注入 Server.MaxRequestBody。
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeJSONWithLimit(w, r, dst, defaultMaxBodyBytes)
}

func decodeJSONWithLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return apperrors.New(apperrors.ErrInvalidParam, "invalid JSON body: "+err.Error(), err)
	}
	return nil
}
