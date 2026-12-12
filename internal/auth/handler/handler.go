// Package handler 提供 Auth 模块的登录/令牌/身份端点。
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	audittypes "github.com/modelflow/modelflow/internal/audit/types"
	"github.com/modelflow/modelflow/internal/auth/service"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/response"
)

// Handler 处理登录、刷新、登出、改密、身份查询。
type Handler struct {
	login      *service.LoginService
	refresh    *service.RefreshService
	admin      *service.AdminService
	cookieCfg  CookieConfig
	refreshTTL time.Duration // 用于 Cookie MaxAge，与 refresh token TTL 对齐
}

func NewHandler(login *service.LoginService, refresh *service.RefreshService, admin *service.AdminService) *Handler {
	return &Handler{login: login, refresh: refresh, admin: admin,
		cookieCfg: DefaultCookieConfig(), refreshTTL: 7 * 24 * time.Hour}
}

// SetCookieConfig 覆盖 Cookie 属性（如本地 HTTP 开发关闭 Secure）。
func (h *Handler) SetCookieConfig(cfg CookieConfig) { h.cookieCfg = cfg }

// SetRefreshTTL 设置 Cookie 有效期，与 refresh token TTL 保持一致。
func (h *Handler) SetRefreshTTL(ttl time.Duration) { h.refreshTTL = ttl }

// auditenrich 为公开端点的审计记录补充认证主体（登录成功后才有身份）。
func auditenrich(r *http.Request, userID, tenantID, email string) {
	audittypes.Enrich(r.Context(), func(m *audittypes.Meta) {
		m.ActorType = audittypes.ActorUser
		m.ActorUserID = userID
		m.TenantID = tenantID
		m.ActorEmail = email
	})
}

// Login 处理 POST /api/v1/auth/login（公开）。
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var body atypes.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body: "+err.Error(), nil))
		return
	}
	result, err := h.login.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		// L-5：账号级退避锁定返回 429 + Retry-After，便于客户端按提示重试。
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) && appErr.Code == apperrors.ErrLoginThrottled {
			w.Header().Set("Retry-After", "30")
		}
		response.Fail(w, err)
		return
	}
	// 登录是公开端点，无 AuthContext；补充审计主体与租户，使事件可按租户归档。
	if result.User != nil {
		auditenrich(r, result.User.ID, result.User.TenantID, result.User.Email)
	}
	// refresh token 只进 HttpOnly Cookie：响应体清空，XSS 无法窃取。
	SetRefreshCookie(w, result.RefreshToken, h.refreshTTL, h.cookieCfg)
	result.RefreshToken = ""
	response.Success(w, result)
}

// Refresh 处理 POST /api/v1/auth/refresh（公开，凭 refresh token 认证）。
// 浏览器模式从 HttpOnly Cookie 读取（需通过 CSRF 校验）；保留 JSON body 兼容非浏览器客户端。
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	raw := RefreshFromCookie(r)
	if raw != "" {
		// Cookie 自动携带身份，必须做 CSRF 防护（SameSite 之外的纵深）。
		if err := ValidateCSRF(r); err != nil {
			response.Fail(w, err)
			return
		}
	} else {
		var body struct {
			RefreshToken string `json:"refresh_token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw = body.RefreshToken
	}
	if raw == "" {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "refresh_token is required", nil))
		return
	}
	result, err := h.refresh.Refresh(r.Context(), raw)
	if err != nil {
		// 续期失败（含重放检测）时清除 Cookie，强制重新登录。
		ClearRefreshCookie(w, h.cookieCfg)
		response.Fail(w, err)
		return
	}
	// 轮换后的新 refresh token 再次写入 HttpOnly Cookie，响应体不返回。
	SetRefreshCookie(w, result.RefreshToken, h.refreshTTL, h.cookieCfg)
	result.RefreshToken = ""
	response.Success(w, result)
}

// Logout 处理 POST /api/v1/auth/logout（吊销呈现的刷新令牌族并清除 Cookie）。
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	raw := RefreshFromCookie(r)
	if raw != "" {
		if err := ValidateCSRF(r); err != nil {
			response.Fail(w, err)
			return
		}
	} else {
		var body struct {
			RefreshToken string `json:"refresh_token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw = body.RefreshToken
	}
	if raw != "" {
		if err := h.refresh.Logout(r.Context(), raw); err != nil {
			response.Fail(w, err)
			return
		}
	}
	ClearRefreshCookie(w, h.cookieCfg)
	response.Success(w, map[string]string{"status": "logged_out"})
}

// ChangePassword 处理 POST /api/v1/auth/change-password（自助改密，改后全局下线）。
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	authz := gwmw.AuthContextFromContext(r.Context())
	if authz == nil || authz.UserID == "" {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Fail(w, apperrors.New(apperrors.ErrInvalidParam, "invalid request body", nil))
		return
	}
	if err := h.admin.ChangeOwnPassword(r.Context(), authz.UserID, body.CurrentPassword, body.NewPassword); err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, map[string]string{"status": "password_changed"})
}

// Me 处理 GET /api/v1/auth/me。
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	authz := gwmw.AuthContextFromContext(r.Context())
	if authz == nil {
		response.Fail(w, apperrors.New(apperrors.ErrUnauthorized, "authentication required", nil))
		return
	}
	claims := &atypes.Claims{Subject: authz.UserID}
	result, err := h.login.Me(r.Context(), claims)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Success(w, result)
}
