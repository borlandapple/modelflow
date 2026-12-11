// Package handler — HttpOnly Cookie 与 CSRF 防护工具（P0-4）。
//
// refresh token 通过 Set-Cookie 下发，浏览器 JS 无法读取（HttpOnly），
// 配合 SameSite=Strict 与 Origin 校验抵御 CSRF。access token 仍走响应体。
package handler

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

const (
	// RefreshCookieName 是 refresh token 的 Cookie 名（与 docs/10-security/02 建议一致）。
	RefreshCookieName = "mf_refresh_token"
	// RefreshCookiePath 限制 Cookie 只随认证端点发送，降低泄露面。
	RefreshCookiePath = "/api/v1/auth"
)

// CookieConfig 控制 Cookie 属性，可由配置覆盖（默认安全值）。
type CookieConfig struct {
	Secure   bool   // 默认 true；HTTP 本地开发可显式关闭
	SameSite string // "Strict"（默认）/ "Lax" / "None"（None 要求 Secure）
	Domain   string // 通常留空（host-only），跨子域时由部署配置指定
	MaxAge   int    // 秒；0 表示沿用 refresh TTL 传入值
}

// DefaultCookieConfig 返回生产安全默认值。
func DefaultCookieConfig() CookieConfig {
	return CookieConfig{Secure: true, SameSite: "Strict"}
}

// effectiveCookie 归一化 Cookie 属性：空 SameSite 取 Strict；
// SameSite=None 按浏览器规范强制 Secure（否则现代浏览器直接拒绝该 Cookie）。
// 默认 Strict 与本地开发 HTTP+Strict 不受影响。
func effectiveCookie(cfg CookieConfig) (secure bool, sameSite http.SameSite, mode string) {
	mode = cfg.SameSite
	if mode == "" {
		mode = "Strict"
	}
	secure = cfg.Secure
	if strings.EqualFold(mode, "none") {
		secure = true
	}
	return secure, sameSiteToMode(mode), mode
}

// SetRefreshCookie 以 HttpOnly Cookie 下发 refresh token。
func SetRefreshCookie(w http.ResponseWriter, token string, ttl time.Duration, cfg CookieConfig) {
	secure, sameSite, _ := effectiveCookie(cfg)
	maxAge := cfg.MaxAge
	if maxAge <= 0 {
		maxAge = int(ttl.Seconds())
	}
	c := &http.Cookie{
		Name:     RefreshCookieName,
		Value:    token,
		Path:     RefreshCookiePath,
		Domain:   cfg.Domain,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	}
	http.SetCookie(w, c)
}

// ClearRefreshCookie 立即清除 refresh Cookie（登出/续期失败时调用）。
func ClearRefreshCookie(w http.ResponseWriter, cfg CookieConfig) {
	secure, sameSite, _ := effectiveCookie(cfg)
	http.SetCookie(w, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     RefreshCookiePath,
		Domain:   cfg.Domain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
}

// RefreshFromCookie 优先从 Cookie 读取 refresh token；缺失返回空串。
func RefreshFromCookie(r *http.Request) string {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil || c.Value == "" {
		return ""
	}
	return c.Value
}

func sameSiteToMode(s string) http.SameSite {
	switch strings.ToLower(s) {
	case "lax":
		return http.SameSiteLaxMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteStrictMode
	}
}

// ValidateCSRF 对依赖 Cookie 自动携带身份的状态变更请求做 Origin 校验。
//
// SameSite=Strict 已是强防护；Origin 校验作为纵深防御：若浏览器发送了 Origin，
// 要求其 host 与请求 Host 一致（忽略端口差异以兼容反代）。无 Origin 的非浏览器
// 客户端（curl/SDK）放行——它们不自动携带 Cookie，不受 CSRF 影响。
func ValidateCSRF(r *http.Request) error {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return nil
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return apperrors.New(apperrors.ErrForbidden, "invalid Origin header", nil)
	}
	// r.Host 可能是 host:port，比较 hostname 部分。
	host := r.Host
	if h, _, err := strings.Cut(host, ":"); err {
		host = h
	}
	if !strings.EqualFold(u.Hostname(), host) {
		return apperrors.New(apperrors.ErrForbidden, "CSRF: Origin mismatch", nil)
	}
	return nil
}
