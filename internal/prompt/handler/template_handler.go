package handler

import (
	"net/http"

	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/prompt/service"
	"github.com/modelflow/modelflow/internal/prompt/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
)

// TemplateHandler 处理 Prompt 模板管理请求。
type TemplateHandler struct {
	svc *service.TemplateService
}

// NewTemplateHandler 创建模板 Handler。
func NewTemplateHandler(svc *service.TemplateService) *TemplateHandler {
	return &TemplateHandler{svc: svc}
}

// templateRequest 是创建 / 更新模板的请求体。
type templateRequest struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Content     string   `json:"content"`
	Variables   []string `json:"variables"`
}

// renderTemplateRequest 是模板渲染请求体。
type renderTemplateRequest struct {
	Variables map[string]string `json:"variables"`
}

// resolveTenant 从认证主体解析模板所属租户（跨租户需 tenant:switch）。
func (h *TemplateHandler) resolveTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenant, err := gwmw.ResolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return "", false
	}
	if tenant != "" && !validate.IsUUID(tenant) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "tenant_id must be a UUID", nil))
		return "", false
	}
	return tenant, true
}

// List 处理 GET /api/v1/prompts/templates。
func (h *TemplateHandler) List(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), tenant)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, items)
}

// Get 处理 GET /api/v1/prompts/templates/{id}。
func (h *TemplateHandler) Get(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	// ID 校验交给 TemplateService：它放行内置模板 ID（builtin-*），
	// 对自定义模板用严格 UUID 正则校验。handler 层再做 UUID 前置校验
	// 会让内置模板的详情/渲染必然 400。
	id := r.PathValue("id")
	detail, err := h.svc.Get(r.Context(), tenant, id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, detail)
}

// Create 处理 POST /api/v1/prompts/templates。
func (h *TemplateHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body templateRequest
	if err := decodeJSON(w, r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	t, err := h.svc.Create(r.Context(), tenantID, body.input())
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, t)
}

// Update 处理 PUT /api/v1/prompts/templates/{id}。
func (h *TemplateHandler) Update(w http.ResponseWriter, r *http.Request) {
	var body templateRequest
	if err := decodeJSON(w, r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	// 同上：内置模板的只读判定与自定义模板的 UUID 校验均在 Service 层完成。
	id := r.PathValue("id")
	t, err := h.svc.Update(r.Context(), tenantID, id, body.input())
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, t)
}

// Render 处理 POST /api/v1/prompts/templates/{id}/render。
func (h *TemplateHandler) Render(w http.ResponseWriter, r *http.Request) {
	var body renderTemplateRequest
	if err := decodeJSON(w, r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	tenantID, ok := h.resolveTenant(w, r)
	if !ok {
		return
	}
	// 同上：Render 内部经 Service.Get 处理内置模板，handler 不做 UUID 前置校验。
	id := r.PathValue("id")
	rendered, err := h.svc.Render(r.Context(), tenantID, id, body.Variables)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]string{"content": rendered})
}

func (b templateRequest) input() types.TemplateInput {
	return types.TemplateInput{
		Name:        b.Name,
		Type:        b.Type,
		Description: b.Description,
		Content:     b.Content,
		Variables:   b.Variables,
	}
}
