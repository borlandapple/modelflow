package handler

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// SPAHandler 静态托管前端构建产物（免 nginx 的一键启动形态）。
// distDir 下需有 index.html；未命中的路径回退 index.html（前端路由接管）。
func SPAHandler(distDir string) http.Handler {
	index := filepath.Join(distDir, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// URL 路径必须用 path.Clean（slash 语义）；filepath.Clean 在 Windows 会转成反斜杠，破坏前缀判断
		clean := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))

		// API 前缀绝不回退到页面：否则拼错的管理端点会返回 200 HTML
		if strings.HasPrefix(clean, "/api/") || strings.HasPrefix(clean, "/v1/") {
			http.NotFound(w, r)
			return
		}
		if clean == "/" {
			clean = "/index.html"
		}
		file := filepath.Join(distDir, filepath.FromSlash(clean))

		// 防目录穿越：限定在 distDir 内
		absDist, _ := filepath.Abs(distDir)
		absIndex, _ := filepath.Abs(index)
		absFile, _ := filepath.Abs(file)
		if !strings.HasPrefix(absFile, absDist+string(os.PathSeparator)) && absFile != absIndex {
			http.NotFound(w, r)
			return
		}

		if st, err := os.Stat(file); err == nil && !st.IsDir() {
			setCacheHeaders(w, clean)
			w.Header().Set("Content-Type", mimeByExt(clean))
			http.ServeFile(w, r, file)
			return
		}

		// SPA fallback
		setCacheHeaders(w, "/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		f, err := os.Open(index)
		if err != nil {
			http.Error(w, "frontend not built: run `npm --prefix web run build`", http.StatusNotFound)
			return
		}
		defer f.Close()
		if r.Method == http.MethodHead {
			return
		}
		_, _ = io.Copy(w, f)
	})
}

func setCacheHeaders(w http.ResponseWriter, urlPath string) {
	if strings.HasPrefix(urlPath, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
}

var mimeMap = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "application/javascript",
	".mjs":         "application/javascript",
	".css":         "text/css",
	".json":        "application/json",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".ico":         "image/x-icon",
	".woff":        "font/woff",
	".ttf":         "font/ttf",
	".map":         "application/json",
	".webmanifest": "application/manifest+json",
}

func mimeByExt(p string) string {
	if t, ok := mimeMap[strings.ToLower(filepath.Ext(p))]; ok {
		return t
	}
	return "application/octet-stream"
}

// ResolveWebDist 返回可用的前端产物目录；无则返回 ""。
// 优先级：MOMELFLOW_WEB_DIST > ./web/dist > ./dist。
func ResolveWebDist() string {
	candidates := []string{}
	if v := os.Getenv("MOMELFLOW_WEB_DIST"); v != "" {
		candidates = append(candidates, v)
	}
	candidates = append(candidates, filepath.Join("web", "dist"), "dist")
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
			slog.Info("serving frontend from disk", "dir", dir)
			return dir
		}
	}
	return ""
}
