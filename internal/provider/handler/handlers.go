// Package handler provides HTTP handlers for Provider management API.
package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	"github.com/modelflow/modelflow/internal/provider/repository"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/netguard"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
)

// ProviderHandler handles /api/v1/providers management endpoints.
type ProviderHandler struct {
	manager *service.ProviderManager
	secret  *service.SecretManager
	repo    *repository.ProviderRepo
}

// checkProviderTenant 是租户归属判断的纯函数，便于单测（auth=nil 表示 dev 放行）。
// 平台管理员（tenant:switch 或通配）可跨租户，其余主体仅限本租户。
func checkProviderTenant(cfgTenantID, targetTenantID string, auth *gwid.AuthContext, isPlatformAdmin bool) error {
	if auth == nil || isPlatformAdmin {
		return nil // 未认证（dev 开关）或平台管理员放行
	}
	if targetTenantID == "" {
		targetTenantID = auth.TenantID
	}
	if targetTenantID != "" && cfgTenantID != targetTenantID {
		return apperrors.New(apperrors.ErrForbidden, "provider belongs to another tenant", nil)
	}
	return nil
}

// assertProviderTenant 校验目标 Provider 是否属于调用者可操作的租户（安全修复）。
// provider_configs 含 tenant_id 但按 id 查询不自带隔离；六个按 id 的端点此前均无归属校验，
// 持 provider:write 的租户用户可凭他人 UUID 读取/篡改配置，故统一在此收口。
// 权限口径与 ResolveTenant 一致：平台管理员（tenant:switch）可跨租户，其余仅限本租户。
func (h *ProviderHandler) assertProviderTenant(r *http.Request, cfg *types.ProviderConfig) error {
	a := gwmw.AuthContextFromContext(r.Context())
	target, err := gwmw.ResolveTenant(r)
	if err != nil {
		return err
	}
	platform := a != nil && a.IsPlatformAdmin
	return checkProviderTenant(cfg.TenantID, target, a, platform)
}

// loadProviderForRequest 按 id 读取并校验租户归属，返回 (cfg, error)。
// 供 Delete/Toggle/TestConnection/Health 等只拿 id 的端点统一调用。
func (h *ProviderHandler) loadProviderForRequest(r *http.Request, id string) (*types.ProviderConfig, error) {
	cfg, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "provider not found: "+id, nil)
	}
	if err := h.assertProviderTenant(r, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// NewProviderHandler creates a new provider management handler.
func NewProviderHandler(manager *service.ProviderManager, secret *service.SecretManager, repo *repository.ProviderRepo) *ProviderHandler {
	return &ProviderHandler{
		manager: manager,
		secret:  secret,
		repo:    repo,
	}
}

// List handles GET /api/v1/providers.
func (h *ProviderHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	tenantID, err := resolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}

	enabledOnly := r.URL.Query().Get("enabled_only") == "true"

	configs, err := h.repo.List(ctx, tenantID, enabledOnly)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, configs)
}

// Get handles GET /api/v1/providers/{id}.
func (h *ProviderHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := extractID(r, "id")
	if !validate.IsUUID(id) || id == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider id must be a UUID", nil))
		return
	}

	cfg, err := h.repo.GetByID(ctx, id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if cfg == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "provider not found: "+id, nil))
		return
	}
	if err := h.assertProviderTenant(r, cfg); err != nil {
		response.Fail(w, err)
		return
	}

	// Also attach runtime health info from manager
	snapshots := h.manager.Snapshot()
	for _, s := range snapshots {
		if s.ProviderID == id {
			cfg.HealthStatus = s.Health
			break
		}
	}

	response.Success(w, cfg)
}

// Create handles POST /api/v1/providers.
func (h *ProviderHandler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var body struct {
		TenantID     string         `json:"tenant_id"`
		Name         string         `json:"name"`
		ProviderType string         `json:"provider_type"`
		BaseURL      string         `json:"base_url"`
		Description  string         `json:"description"`
		Enabled      bool           `json:"enabled"`
		APIKey       string         `json:"api_key,omitempty"` // encrypted before storage
		Config       map[string]any `json:"config,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}

	if body.Name == "" || body.ProviderType == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "name, provider_type are required", nil))
		return
	}
	// 订阅制套餐（火山 Plan / 百炼 Token Plan）有官方默认端点：留空时自动补齐，其余类型仍强制要求 base_url。
	if body.BaseURL == "" {
		body.BaseURL = types.DefaultBaseURL(types.ProviderType(body.ProviderType))
	}
	if body.BaseURL == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "base_url is required", nil))
		return
	}
	// SSRF guard: reject unsafe schemes / cloud metadata endpoints at write time.
	// Private/loopback hosts are allowed (Ollama / local vLLM), but are re-checked
	// against resolved IPs by the adapter's guarded transport at request time.
	if err := netguard.ValidateOutboundURL(body.BaseURL, netguard.Local); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid base_url: "+err.Error(), nil))
		return
	}

	cfg := &types.ProviderConfig{
		TenantID:     body.TenantID,
		Name:         body.Name,
		ProviderType: types.ProviderType(body.ProviderType),
		BaseURL:      body.BaseURL,
		Description:  body.Description,
		Enabled:      body.Enabled,
		HealthStatus: types.HealthUnknown,
		Config:       body.Config,
	}
	// 租户以认证主体为准，禁止用 body.tenant_id 越权创建到他租户（安全修复）。
	// ResolveTenant 已统一校验 tenant:switch；body.tenant_id 与之冲突即拒绝。
	tenant, err := resolveTenant(r)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if cfg.TenantID != "" && tenant != "" && cfg.TenantID != tenant {
		response.Fail(w, apperrors.New(apperrors.ErrForbidden, "cannot create provider for another tenant", nil))
		return
	}
	if tenant != "" {
		cfg.TenantID = tenant
	}

	// Persist to DB first
	if err := h.repo.Create(ctx, cfg); err != nil {
		response.Fail(w, err)
		return
	}

	// If API key provided, encrypt and store via secret manager
	if body.APIKey != "" {
		if err := h.secret.SetSecret(ctx, cfg.ID, "api_key", body.APIKey); err != nil {
			response.Fail(w, err)
			return
		}
	}

	// Register with manager (runtime)
	if err := h.manager.RegisterConfig(ctx, cfg); err != nil {
		response.Fail(w, err)
		return
	}

	response.Created(w, cfg)
}

// Update handles PUT /api/v1/providers/{id}.
func (h *ProviderHandler) Update(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := extractID(r, "id")
	if !validate.IsUUID(id) || id == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider id must be a UUID", nil))
		return
	}

	var body struct {
		Name        string         `json:"name"`
		BaseURL     string         `json:"base_url"`
		Description string         `json:"description"`
		Enabled     *bool          `json:"enabled"`
		APIKey      string         `json:"api_key,omitempty"`
		Config      map[string]any `json:"config,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}

	// Get current
	cfg, err := h.repo.GetByID(ctx, id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	if cfg == nil {
		response.Fail(w, apperrors.New(apperrors.ErrNotFound, "provider not found: "+id, nil))
		return
	}
	if err := h.assertProviderTenant(r, cfg); err != nil {
		response.Fail(w, err)
		return
	}

	if body.Name != "" {
		cfg.Name = body.Name
	}
	if body.BaseURL != "" {
		if err := netguard.ValidateOutboundURL(body.BaseURL, netguard.Local); err != nil {
			response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid base_url: "+err.Error(), nil))
			return
		}
		cfg.BaseURL = body.BaseURL
	}
	if body.Description != "" {
		cfg.Description = body.Description
	}
	if body.Enabled != nil {
		cfg.Enabled = *body.Enabled
	}
	if body.Config != nil {
		cfg.Config = body.Config
	}

	if err := h.repo.Update(ctx, cfg); err != nil {
		response.Fail(w, err)
		return
	}

	// Update secret if provided
	if body.APIKey != "" {
		if err := h.secret.SetSecret(ctx, cfg.ID, "api_key", body.APIKey); err != nil {
			response.Fail(w, err)
			return
		}
	}

	// Re-register with manager
	if cfg.Enabled {
		if err := h.manager.RegisterConfig(ctx, cfg); err != nil {
			response.Fail(w, err)
			return
		}
	}

	response.Success(w, cfg)
}

// Delete handles DELETE /api/v1/providers/{id}.
func (h *ProviderHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := extractID(r, "id")
	if !validate.IsUUID(id) || id == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider id must be a UUID", nil))
		return
	}

	if _, err := h.loadProviderForRequest(r, id); err != nil {
		response.Fail(w, err)
		return
	}
	if err := h.repo.Delete(ctx, id); err != nil {
		response.Fail(w, err)
		return
	}
	h.manager.Deregister(id)

	response.Success(w, map[string]string{"id": id, "status": "deleted"})
}

// TestConnection handles POST /api/v1/providers/{id}/test.
// Does not require the provider to be registered in manager yet.
func (h *ProviderHandler) TestConnection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := extractID(r, "id")
	if !validate.IsUUID(id) || id == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider id must be a UUID", nil))
		return
	}

	// 校验归属：否则可用他人 provider id 借其密钥对外探测。
	if _, err := h.loadProviderForRequest(r, id); err != nil {
		response.Fail(w, err)
		return
	}
	result, err := h.manager.GetHealth(ctx, id)
	if err != nil {
		// If not registered, try creating a temp adapter and health checking
		response.Fail(w, err)
		return
	}
	// 手动连接测试成功后，把实测状态立即写回，让列表健康徽章与"上次检查"
	// 同步刷新，避免用户看到"弹窗健康、列表仍是上一次后台探测的红标"。
	if result != nil && h.repo != nil {
		if updateErr := h.repo.UpdateHealth(ctx, id, result.Status); updateErr != nil {
			slog.Warn("failed to persist manual connection-test health",
				"provider_id", id, "status", result.Status, "error", updateErr)
		}
	}
	response.Success(w, result)
}

// Toggle handles POST /api/v1/providers/{id}/toggle.
func (h *ProviderHandler) Toggle(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := extractID(r, "id")
	if !validate.IsUUID(id) || id == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider id must be a UUID", nil))
		return
	}

	var body struct {
		Enabled bool `json:"enabled"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	if _, err := h.loadProviderForRequest(r, id); err != nil {
		response.Fail(w, err)
		return
	}
	if err := h.repo.ToggleEnabled(ctx, id, body.Enabled); err != nil {
		response.Fail(w, err)
		return
	}

	if !body.Enabled {
		h.manager.Deregister(id)
	} else {
		cfg, _ := h.repo.GetByID(ctx, id)
		if cfg != nil {
			if err := h.manager.RegisterConfig(ctx, cfg); err != nil {
				response.Fail(w, err)
				return
			}
		}
	}

	response.Success(w, map[string]any{"id": id, "enabled": body.Enabled})
}

// Health handles GET /api/v1/providers/{id}/health.
func (h *ProviderHandler) Health(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := extractID(r, "id")
	if !validate.IsUUID(id) || id == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "provider id must be a UUID", nil))
		return
	}

	if _, err := h.loadProviderForRequest(r, id); err != nil {
		response.Fail(w, err)
		return
	}
	result, err := h.manager.GetHealth(ctx, id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, result)
}

// --- helpers ---

func extractID(r *http.Request, name string) string {
	// Go 1.22 path params via PathValue
	if v := r.PathValue(name); v != "" {
		return v
	}
	// Fallback: last path segment for older Go
	parts := strings.Split(strings.TrimRight(r.URL.Path, "/"), "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}

func resolveTenant(r *http.Request) (string, error) {
	// 生产：从认证主体解析租户；跨租户需 tenant:switch（gateway middleware 统一判定）。
	return gwmw.ResolveTenant(r)
}
