package handler

import (
	"encoding/json"
	"net/http"

	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/prompt/adapter"
	"github.com/modelflow/modelflow/internal/provider/repository"
	providerservice "github.com/modelflow/modelflow/internal/provider/service"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
	"strconv"
)

// ModelsAdminHandler 处理 model_registry 管理 API（TASK-P09-006）。
// 租户解析用包内 resolveTenant（见 handlers.go）。
type ModelsAdminHandler struct {
	registry *repository.ModelRegistryRepo
	manager  *providerservice.ProviderManager
}

func NewModelsAdminHandler(manager *providerservice.ProviderManager, registry *repository.ModelRegistryRepo) *ModelsAdminHandler {
	return &ModelsAdminHandler{registry: registry, manager: manager}
}

// List 处理 GET /api/v1/models?tenant_id=&provider_id=&name=&limit=&offset=
// （limit<=0 返回全量，兼容旧行为；name 对展示名/外部 ID 模糊匹配）。
func (h *ModelsAdminHandler) List(w http.ResponseWriter, r *http.Request) {
	filter, err := modelFilterFrom(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	limit, offset, err := pageParams(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	models, err := h.registry.List(r.Context(), filter, limit, offset)
	if err != nil {
		response.Fail(w, err)
		return
	}
	// P2-3: total in the same response; /count endpoint kept for compatibility.
	total, err := h.registry.Count(r.Context(), filter)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.SuccessList(w, models, total)
}

// ListCount 处理 GET /api/v1/models/count（过滤口径同 List）。
func (h *ModelsAdminHandler) ListCount(w http.ResponseWriter, r *http.Request) {
	filter, err := modelFilterFrom(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	n, err := h.registry.Count(r.Context(), filter)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]int64{"count": n})
}

// modelFilterFrom 解析租户（含 tenant:switch 覆盖）+ provider + name 过滤。
func modelFilterFrom(r *http.Request) (repository.ModelFilter, error) {
	tenantID, err := resolveTenant(r)
	if err != nil {
		return repository.ModelFilter{}, err
	}
	providerID := r.URL.Query().Get("provider_id")
	if !validate.IsUUID(providerID) {
		return repository.ModelFilter{}, apperrors.New(apperrors.ErrInvalidParam, "provider_id must be a UUID", nil)
	}
	filter := repository.ModelFilter{
		TenantID:   tenantID,
		ProviderID: providerID,
		Keyword:    r.URL.Query().Get("name"),
	}
	// ?enabled=true|false 按模型启用状态过滤；?available=true 叠加数据面完整口径
	// （启用 + active + chat + Provider 启用），与 /v1/models 返回值逐项一致。
	if v := r.URL.Query().Get("enabled"); v != "" {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			return repository.ModelFilter{}, apperrors.New(apperrors.ErrInvalidParam, "enabled must be true or false", nil)
		}
		filter.Enabled = &enabled
	}
	if v := r.URL.Query().Get("available"); v != "" {
		available, err := strconv.ParseBool(v)
		if err != nil {
			return repository.ModelFilter{}, apperrors.New(apperrors.ErrInvalidParam, "available must be true or false", nil)
		}
		filter.Available = available
	}
	// ?include_deleted=true 查看归档模型；?deleted_only=true 只看归档模型
	if v := r.URL.Query().Get("include_deleted"); v != "" {
		include, err := strconv.ParseBool(v)
		if err != nil {
			return repository.ModelFilter{}, apperrors.New(apperrors.ErrInvalidParam, "include_deleted must be true or false", nil)
		}
		filter.IncludeDeleted = include
	}
	if v := r.URL.Query().Get("deleted_only"); v != "" {
		only, err := strconv.ParseBool(v)
		if err != nil {
			return repository.ModelFilter{}, apperrors.New(apperrors.ErrInvalidParam, "deleted_only must be true or false", nil)
		}
		filter.DeletedOnly = only
	}
	return filter, nil
}

// pageParams 解析 limit/offset（limit=0 表示不分页）。
func pageParams(r *http.Request) (limit, offset int, err error) {
	if v := r.URL.Query().Get("limit"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 {
			return 0, 0, apperrors.New(apperrors.ErrInvalidParam, "invalid limit", nil)
		}
		limit = n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 {
			return 0, 0, apperrors.New(apperrors.ErrInvalidParam, "invalid offset", nil)
		}
		offset = n
	}
	return limit, offset, nil
}

// Get 处理 GET /api/v1/models/{id}。
func (h *ModelsAdminHandler) Get(w http.ResponseWriter, r *http.Request) {
	if !validate.IsUUID(r.PathValue("id")) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model id must be a UUID", nil))
		return
	}
	if err := h.assertModelTenant(r, r.PathValue("id")); err != nil {
		response.Fail(w, err)
		return
	}
	m, err := h.registry.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		response.Fail(w, err)
		return
	}
	if m == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "model not found", nil))
		return
	}
	response.Success(w, m)
}

// Capabilities 处理 GET /api/v1/models/{id}/capabilities。
// 将注册表的原始能力标签解析为带状态/来源/窗口的适配能力集，供前端与 Prompt 适配链路核对。
func (h *ModelsAdminHandler) Capabilities(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model id must be a UUID", nil))
		return
	}
	m, err := h.registry.Get(r.Context(), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if m == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "model not found", nil))
		return
	}
	tenantID, err := resolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if tenantID != "" && m.TenantID != tenantID {
		response.Fail(w, apperrors.New(apperrors.ErrForbidden, "cannot read capabilities in another tenant", nil))
		return
	}
	caps := adapter.CapabilitiesFromInfo(adapter.CapabilityInfo{
		ProviderType:  m.ProviderType,
		ModelID:       m.ExternalModelID,
		TenantID:      m.TenantID,
		Tags:          m.Capabilities,
		ContextWindow: int64(m.ContextWindow),
		Metadata: adapter.CapabilityMetadata{
			Source:     "model_registry:" + m.ID,
			Confidence: "high",
			Version:    "registry-v2",
		},
	})
	response.Success(w, map[string]any{
		"model_id":     m.ID,
		"source_tags":  m.Capabilities,
		"capabilities": caps,
	})
}

type createModelBody struct {
	TenantID        string   `json:"tenant_id"`
	ProviderID      string   `json:"provider_id"`
	ExternalModelID string   `json:"external_model_id"`
	DisplayName     string   `json:"display_name"`
	ContextWindow   int      `json:"context_window"`
	Capabilities    []string `json:"capabilities"`
	ModelType       string   `json:"model_type"`
	Enabled         *bool    `json:"enabled"`
}

// Create 处理 POST /api/v1/models。
func (h *ModelsAdminHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body createModelBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}
	if body.ProviderID == "" || body.ExternalModelID == "" || body.DisplayName == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam,
			"provider_id, external_model_id and display_name are required", nil))
		return
	}
	if !validate.IsUUID(body.ProviderID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider_id must be a UUID", nil))
		return
	}
	tenant, err := resolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	body.TenantID = tenant
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}

	m, created, err := h.registry.Create(r.Context(), &repository.CreateInput{
		TenantID: body.TenantID, ProviderID: body.ProviderID,
		ExternalModelID: body.ExternalModelID, DisplayName: body.DisplayName,
		ContextWindow: body.ContextWindow, Capabilities: body.Capabilities,
		ModelType: body.ModelType, Enabled: enabled,
	})
	if err != nil {
		response.Fail(w, err)
		return
	}
	if !created {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam,
			"model already registered for this provider", nil))
		return
	}
	response.Created(w, m)
}

type updateModelBody struct {
	DisplayName   *string   `json:"display_name"`
	ContextWindow *int      `json:"context_window"`
	Capabilities  *[]string `json:"capabilities"`
	Status        *string   `json:"status"`
	Enabled       *bool     `json:"enabled"`
}

// Update 处理 PUT /api/v1/models/{id}（部分更新）。
func (h *ModelsAdminHandler) Update(w http.ResponseWriter, r *http.Request) {
	var body updateModelBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}
	if body.Status != nil {
		switch *body.Status {
		case "active", "deprecated", "disabled":
		default:
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam,
				"status must be active|deprecated|disabled", nil))
			return
		}
	}

	if !validate.IsUUID(r.PathValue("id")) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model id must be a UUID", nil))
		return
	}
	if err := h.assertModelTenant(r, r.PathValue("id")); err != nil {
		response.Fail(w, err)
		return
	}
	m, found, err := h.registry.Update(r.Context(), r.PathValue("id"), &repository.UpdateInput{
		DisplayName: body.DisplayName, ContextWindow: body.ContextWindow,
		Capabilities: body.Capabilities, Status: body.Status, Enabled: body.Enabled,
	})
	if err != nil {
		response.Fail(w, err)
		return
	}
	if !found {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "model not found", nil))
		return
	}
	response.Success(w, m)
}

// Delete 处理 DELETE /api/v1/models/{id}。
// 有历史引用时自动归档并返回 status=archived，无引用时硬删除返回 status=deleted。
func (h *ModelsAdminHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model id must be a UUID", nil))
		return
	}
	if err := h.assertModelTenant(r, id); err != nil {
		response.Fail(w, err)
		return
	}
	outcome, err := h.registry.Delete(r.Context(), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if !outcome.Found {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "model not found", nil))
		return
	}
	if outcome.Archived {
		response.Success(w, map[string]any{
			"id": id, "status": "archived",
			"message": "模型已被用量/决策记录引用，已归档（保留历史并停止数据面调用），可在列表中恢复",
		})
		return
	}
	response.Success(w, map[string]string{"id": id, "status": "deleted"})
}

// Restore 处理 POST /api/v1/models/{id}/restore：恢复归档模型并重新启用。
func (h *ModelsAdminHandler) Restore(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "model id must be a UUID", nil))
		return
	}
	if err := h.assertModelTenant(r, id); err != nil {
		response.Fail(w, err)
		return
	}
	ok, err := h.registry.Restore(r.Context(), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "archived model not found", nil))
		return
	}
	response.Success(w, map[string]string{"id": id, "status": "restored"})
}

// assertModelTenant 校验模型属于调用者可操作的租户（跨租户需 tenant:switch）。
func (h *ModelsAdminHandler) assertModelTenant(r *http.Request, id string) error {
	a := gwmw.AuthContextFromContext(r.Context())
	if a == nil || a.IsPlatformAdmin {
		return nil // 未认证（dev 开关）或平台管理员放行
	}
	m, err := h.registry.Get(r.Context(), id)
	if err != nil || m == nil {
		return apperrors.New(apperrors.ErrNotFound, "model not found", err)
	}
	if m.TenantID != a.TenantID {
		return apperrors.New(apperrors.ErrForbidden, "model belongs to another tenant", nil)
	}
	return nil
}

// BatchDelete 处理 POST /api/v1/models/batch-delete，body {"ids":[uuid...]}。
// 逐条独立处理：无引用的硬删（deleted），有引用的归档（archived），他租户计入 failed。
func (h *ModelsAdminHandler) BatchDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}
	if len(body.IDs) == 0 {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "ids is required", nil))
		return
	}
	if len(body.IDs) > 200 {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "too many ids (max 200)", nil))
		return
	}
	a := gwmw.AuthContextFromContext(r.Context())

	var toDelete []string
	res := &repository.BatchDeleteResult{Failed: []repository.BatchDeleteFailure{}}
	for _, id := range body.IDs {
		if !validate.IsUUID(id) {
			res.Failed = append(res.Failed, repository.BatchDeleteFailure{ID: id, Reason: "invalid uuid"})
			continue
		}
		// 租户归属检查（平台管理员/未认证放行）
		if a != nil && !a.IsPlatformAdmin {
			m, err := h.registry.Get(r.Context(), id)
			if err != nil {
				res.Failed = append(res.Failed, repository.BatchDeleteFailure{ID: id, Reason: err.Error()})
				continue
			}
			if m == nil {
				res.Failed = append(res.Failed, repository.BatchDeleteFailure{ID: id, Reason: "not found"})
				continue
			}
			if m.TenantID != a.TenantID {
				res.Failed = append(res.Failed, repository.BatchDeleteFailure{ID: id, Reason: "belongs to another tenant"})
				continue
			}
		}
		toDelete = append(toDelete, id)
	}
	if len(toDelete) > 0 {
		r2, err := h.registry.DeleteBatch(r.Context(), toDelete)
		if err != nil {
			response.Fail(w, err)
			return
		}
		res.Deleted = r2.Deleted
		res.Archived = r2.Archived
		res.Failed = append(res.Failed, r2.Failed...)
	}
	response.Success(w, res)
}

type syncBody struct {
	ProviderID string `json:"provider_id"`
	TenantID   string `json:"tenant_id"`
}

// Sync 处理 POST /api/v1/models/sync：从 Provider 实时拉取模型列表，注册缺失项。
func (h *ModelsAdminHandler) Sync(w http.ResponseWriter, r *http.Request) {
	var body syncBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}
	if body.ProviderID == "" || !validate.IsUUID(body.ProviderID) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider_id must be a UUID", nil))
		return
	}
	tenant, err := resolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	body.TenantID = tenant

	remote, err := h.manager.ListModels(r.Context())
	if err != nil {
		response.Fail(w, err)
		return
	}

	created, existed := 0, 0
	for _, rm := range remote {
		if rm.ProviderID != body.ProviderID {
			continue
		}
		ok, err := h.registry.ExistsForProvider(r.Context(), rm.ProviderID, rm.ExternalID)
		if err != nil {
			response.Fail(w, err)
			return
		}
		if ok {
			existed++
			continue
		}
		// 同步进来的模型默认禁用：管理员确认能力与价格后再启用
		if _, wasCreated, err := h.registry.Create(r.Context(), &repository.CreateInput{
			TenantID: body.TenantID, ProviderID: rm.ProviderID,
			ExternalModelID: rm.ExternalID, DisplayName: rm.DisplayName,
			ContextWindow: rm.ContextWindow, Capabilities: rm.Capabilities,
			ModelType: "chat", Enabled: false,
		}); err != nil {
			response.Fail(w, err)
			return
		} else if wasCreated {
			created++
		} else {
			existed++
		}
	}
	response.Success(w, map[string]int{"created": created, "existed": existed})
}
