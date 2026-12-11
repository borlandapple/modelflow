package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/modelflow/modelflow/internal/auth/service"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
	"github.com/modelflow/modelflow/pkg/validate"
)

// AdminHandler 处理用户/角色/API Key/租户管理。认证与基础权限由 gateway NewAuth 保证；
// 这里负责解析有效租户（跨租户需 tenant:switch）与业务校验。
type AdminHandler struct {
	admin *service.AdminService
}

func NewAdminHandler(admin *service.AdminService) *AdminHandler {
	return &AdminHandler{admin: admin}
}

// requireAuth 取回 AuthContext（NewAuth 已保证控制面已认证，此处防御性兜底）。
func requireAuth(r *http.Request) (*gwid.AuthContext, bool) {
	a := gwmw.AuthContextFromContext(r.Context())
	return a, a != nil
}

// effectiveTenant 解析操作的目标租户：默认主体租户；仅当主体持 tenant:switch 且显式传 tenant_id 时覆盖。
// 无权限却传 tenant_id → 返回 error(403)。
func effectiveTenant(r *http.Request, a *gwid.AuthContext) (string, error) {
	want := r.URL.Query().Get("tenant_id")
	if want == "" {
		return a.TenantID, nil
	}
	if !atypes.HasPerm(a.Permissions, atypes.PermTenantSwitch) {
		return "", apperrors.New(apperrors.ErrForbidden, "tenant:switch permission required to target another tenant", nil)
	}
	return want, nil
}

func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil)
	}
	return nil
}

// ---- 用户 ----

// ListUsers 处理 GET /api/v1/users。
func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	tenant, err := effectiveTenant(r, a)
	if err != nil {
		response.Fail(w, err)
		return
	}
	users, err := h.admin.ListUsers(r.Context(), tenant)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, users)
}

// callerFrom 从 AuthContext 构造操作者身份（租户隔离/锁死保护用）。
func callerFrom(a *gwid.AuthContext) service.Caller {
	return service.Caller{
		UserID:          a.UserID,
		TenantID:        a.TenantID,
		IsPlatformAdmin: atypes.HasPerm(a.Permissions, atypes.PermTenantSwitch),
	}
}

// validUserID 校验路径 :id 为 UUID。
func validUserID(w http.ResponseWriter, id string) bool {
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "user id must be a UUID", nil))
		return false
	}
	return true
}

// CreateUser 处理 POST /api/v1/users。
func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		Email    string `json:"email"`
		FullName string `json:"full_name"`
		RoleID   string `json:"role_id"`
		Password string `json:"password"`
		TenantID string `json:"tenant_id"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	u, err := h.admin.CreateUser(r.Context(), callerFrom(a), &service.CreateUserInput{
		Email: body.Email, FullName: body.FullName, RoleID: body.RoleID,
		Password: body.Password, TenantID: body.TenantID,
	})
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Created(w, u)
}

// GetUser 处理 GET /api/v1/users/{id}（用户详情）。
func (h *AdminHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	id := r.PathValue("id")
	if !validUserID(w, id) {
		return
	}
	u, err := h.admin.GetUser(r.Context(), callerFrom(a), id)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, u)
}

// UpdateUser 处理 PUT /api/v1/users/{id}（改姓名/状态）。
func (h *AdminHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		FullName *string `json:"full_name"`
		Status   *string `json:"status"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	id := r.PathValue("id")
	if !validUserID(w, id) {
		return
	}
	if body.Status != nil {
		u, err := h.admin.SetStatus(r.Context(), callerFrom(a), id, *body.Status)
		if err != nil {
			response.Fail(w, err)
			return
		}
		response.Success(w, u)
		return
	}
	u, err := h.admin.UpdateProfile(r.Context(), callerFrom(a), id, body.FullName)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, u)
}

// AssignRole 处理 POST /api/v1/users/{id}/role。
func (h *AdminHandler) AssignRole(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		RoleID string `json:"role_id"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	id := r.PathValue("id")
	if !validUserID(w, id) {
		return
	}
	u, err := h.admin.AssignRole(r.Context(), callerFrom(a), id, body.RoleID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, u)
}

// SetStatus 处理 POST /api/v1/users/{id}/status。
func (h *AdminHandler) SetStatus(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	id := r.PathValue("id")
	if !validUserID(w, id) {
		return
	}
	u, err := h.admin.SetStatus(r.Context(), callerFrom(a), id, body.Status)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, u)
}

// ResetPassword 处理 POST /api/v1/users/{id}/reset-password。
func (h *AdminHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		NewPassword string `json:"new_password"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	id := r.PathValue("id")
	if !validUserID(w, id) {
		return
	}
	if err := h.admin.ResetPassword(r.Context(), callerFrom(a), id, body.NewPassword); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]string{"status": "password_reset"})
}

// DeleteUser 处理 DELETE /api/v1/users/{id}。
func (h *AdminHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	id := r.PathValue("id")
	if !validUserID(w, id) {
		return
	}
	if err := h.admin.DeleteUser(r.Context(), callerFrom(a), id); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]string{"status": "deleted"})
}

// ---- 角色 ----

func (h *AdminHandler) ListRoles(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	roles, err := h.admin.ListRoles(r.Context(), a.TenantID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, roles)
}

func (h *AdminHandler) CreateRole(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	role, err := h.admin.CreateRole(r.Context(), a.TenantID, body.Name, body.Description, body.Permissions)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Created(w, role)
}

func (h *AdminHandler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAuth(r); !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		Description *string   `json:"description"`
		Permissions *[]string `json:"permissions"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	role, err := h.admin.UpdateRole(r.Context(), r.PathValue("id"), body.Description, body.Permissions)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, role)
}

func (h *AdminHandler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAuth(r); !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	if err := h.admin.DeleteRole(r.Context(), r.PathValue("id")); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]string{"status": "deleted"})
}

// ---- API Key ----

func (h *AdminHandler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	tenant, err := effectiveTenant(r, a)
	if err != nil {
		response.Fail(w, err)
		return
	}
	keys, err := h.admin.ListAPIKeys(r.Context(), tenant)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, keys)
}

func (h *AdminHandler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		Name        string `json:"name"`
		OwnerUserID string `json:"owner_user_id"` // 默认=调用者；指定他人需平台管理员
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "name is required", nil))
		return
	}
	plaintext, rec, err := h.admin.CreateAPIKey(r.Context(), callerFrom(a), body.Name, body.OwnerUserID)
	if err != nil {
		response.Fail(w, err)
		return
	}
	// 明文仅此一次返回
	response.Created(w, map[string]any{"api_key": plaintext, "record": rec})
}

// SetKeyStatus 处理 POST /api/v1/api-keys/{id}/status（active ⇄ disabled）。
func (h *AdminHandler) SetKeyStatus(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "api key id must be a UUID", nil))
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	k, err := h.admin.SetKeyStatus(r.Context(), callerFrom(a), id, body.Status)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, k)
}

func (h *AdminHandler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "api key id must be a UUID", nil))
		return
	}
	if err := h.admin.RevokeAPIKey(r.Context(), callerFrom(a), id); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]string{"status": "revoked"})
}

// DeleteAPIKey 处理 DELETE /api/v1/api-keys/{id}/permanent（仅已吊销 key 可永久删除）。
func (h *AdminHandler) DeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	a, ok := requireAuth(r)
	if !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	id := r.PathValue("id")
	if !validate.IsUUID(id) {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "api key id must be a UUID", nil))
		return
	}
	if err := h.admin.DeleteAPIKey(r.Context(), callerFrom(a), id); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]string{"status": "deleted"})
}

// ---- 租户 ----

func (h *AdminHandler) ListTenants(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAuth(r); !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	tenants, err := h.admin.ListTenants(r.Context())
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, tenants)
}

func (h *AdminHandler) CreateTenant(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAuth(r); !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := decodeBody(r, &body); err != nil {
		response.Fail(w, err)
		return
	}
	t, err := h.admin.CreateTenant(r.Context(), body.Name, body.Slug)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Created(w, t)
}

// PermissionCatalog 处理 GET /api/v1/permissions。
func (h *AdminHandler) PermissionCatalog(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAuth(r); !ok {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	response.Success(w, h.admin.PermissionCatalog())
}
