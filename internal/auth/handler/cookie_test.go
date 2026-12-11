package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSetRefreshCookieAttributes(t *testing.T) {
	w := httptest.NewRecorder()
	SetRefreshCookie(w, "secret-refresh-value", 7*24*time.Hour, DefaultCookieConfig())

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("期望 1 个 Cookie，实际 %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != RefreshCookieName {
		t.Errorf("Cookie 名 = %q，期望 %q", c.Name, RefreshCookieName)
	}
	if c.Value != "secret-refresh-value" {
		t.Errorf("Cookie 值不符")
	}
	if !c.HttpOnly {
		t.Error("Cookie 必须 HttpOnly（XSS 不可读）")
	}
	if !c.Secure {
		t.Error("默认必须 Secure")
	}
	if c.SameSite != http.SameSiteStrictMode {
		t.Errorf("SameSite = %v，期望 Strict", c.SameSite)
	}
	if c.Path != RefreshCookiePath {
		t.Errorf("Path = %q，期望 %q", c.Path, RefreshCookiePath)
	}
	if c.MaxAge != int((7 * 24 * time.Hour).Seconds()) {
		t.Errorf("MaxAge = %d，与 refresh TTL 不一致", c.MaxAge)
	}
	// 原始 Set-Cookie 头必须包含属性字面量（浏览器实际收到的内容）。
	raw := w.Header().Get("Set-Cookie")
	for _, attr := range []string{"HttpOnly", "Secure", "SameSite=Strict", "Path=/api/v1/auth"} {
		if !strings.Contains(raw, attr) {
			t.Errorf("Set-Cookie 缺少 %q: %s", attr, raw)
		}
	}
}

func TestClearRefreshCookie(t *testing.T) {
	w := httptest.NewRecorder()
	ClearRefreshCookie(w, DefaultCookieConfig())
	c := w.Result().Cookies()[0]
	if c.MaxAge != -1 || c.Value != "" {
		t.Errorf("清除 Cookie 应 MaxAge=-1 且值为空，实际 %d/%q", c.MaxAge, c.Value)
	}
	if !c.HttpOnly || !c.Secure {
		t.Error("清除时也必须保持 HttpOnly + Secure")
	}
}

func TestRefreshFromCookie(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	r.AddCookie(&http.Cookie{Name: RefreshCookieName, Value: "from-cookie"})
	if got := RefreshFromCookie(r); got != "from-cookie" {
		t.Errorf("从 Cookie 读取 = %q", got)
	}

	// Cookie 名不匹配时返回空。
	r2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	r2.AddCookie(&http.Cookie{Name: "other", Value: "x"})
	if got := RefreshFromCookie(r2); got != "" {
		t.Errorf("无目标 Cookie 应返回空，实际 %q", got)
	}
}

func TestValidateCSRF(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		host   string
		wantOK bool
	}{
		{"无 Origin（非浏览器客户端）", "", "modelflow.example.com:8080", true},
		{"同源带端口", "http://modelflow.example.com:8080", "modelflow.example.com:8080", true},
		{"同源不同端口", "http://modelflow.example.com:3000", "modelflow.example.com:8080", true},
		{"跨站攻击", "http://evil.example.com", "modelflow.example.com:8080", false},
		{"非法 Origin", "not-a-url", "modelflow.example.com", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
			r.Host = tt.host
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			err := ValidateCSRF(r)
			if (err == nil) != tt.wantOK {
				t.Errorf("ValidateCSRF() err=%v，期望通过=%v", err, tt.wantOK)
			}
		})
	}
}

func TestCookieConfigSameSiteModes(t *testing.T) {
	cfg := CookieConfig{Secure: true, SameSite: "Lax"}
	w := httptest.NewRecorder()
	SetRefreshCookie(w, "x", time.Hour, cfg)
	if !strings.Contains(w.Header().Get("Set-Cookie"), "SameSite=Lax") {
		t.Error("Lax 配置未生效")
	}
	w2 := httptest.NewRecorder()
	SetRefreshCookie(w2, "x", time.Hour, CookieConfig{Secure: false})
	if strings.Contains(w2.Header().Get("Set-Cookie"), "Secure") {
		t.Error("本地开发关闭 Secure 应生效")
	}
}

// TestSetRefreshCookieNoneForcesSecure 回归：SameSite=None 必须配 Secure，
// 否则现代浏览器拒绝 Cookie，跨站部署的续期会静默失败。
func TestSetRefreshCookieNoneForcesSecure(t *testing.T) {
	w := httptest.NewRecorder()
	SetRefreshCookie(w, "x", time.Hour, CookieConfig{Secure: false, SameSite: "None"})
	c := w.Result().Cookies()[0]
	if !c.Secure {
		t.Error("SameSite=None 必须强制 Secure")
	}
	if c.SameSite != http.SameSiteNoneMode {
		t.Errorf("SameSite = %v，期望 None", c.SameSite)
	}

	// 默认 Strict + 关闭 Secure 不受影响（本地 HTTP 开发）。
	w2 := httptest.NewRecorder()
	SetRefreshCookie(w2, "x", time.Hour, CookieConfig{Secure: false, SameSite: "Strict"})
	if w2.Result().Cookies()[0].Secure {
		t.Error("Strict + 关闭 Secure 应保持关闭，避免本地 HTTP 开发失效")
	}
}
