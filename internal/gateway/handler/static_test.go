package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeDist(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>SPA</html>"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644)
	return dir
}

func TestSPAHandler(t *testing.T) {
	dist := makeDist(t)
	h := SPAHandler(dist)

	t.Run("根路径返回 index", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SPA") {
			t.Errorf("code=%d body=%q", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("cache = %q", got)
		}
	})

	t.Run("静态资源带 immutable 缓存", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
		if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("code=%d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
			t.Errorf("content-type = %q", ct)
		}
	})

	t.Run("前端路由回退 index", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/routing/strategies", nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SPA") {
			t.Errorf("fallback failed code=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("API 前缀不回退页面", func(t *testing.T) {
		for _, p := range []string{"/api/v1/nope", "/v1/nope"} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
			if rec.Code != 404 {
				t.Errorf("%s code=%d", p, rec.Code)
			}
		}
	})

	t.Run("目录穿越路径仅得到清理后的站内结果", func(t *testing.T) {
		// filepath.Clean("/"+"../../etc/passwd") == "/etc/passwd" → dist 内不存在 → SPA fallback，绝不出目录
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.URL.Path = "/../../etc/passwd"
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SPA") {
			t.Errorf("expected SPA fallback for cleaned path, code=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("dist 无 index 时 404 带指引", func(t *testing.T) {
		h := SPAHandler(t.TempDir())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/anything", nil))
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), "npm") {
			t.Errorf("code=%d body=%q", rec.Code, rec.Body.String())
		}
	})
}
