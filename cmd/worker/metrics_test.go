package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewMetricsServerDisabled(t *testing.T) {
	if srv := newMetricsServer("", ""); srv != nil {
		t.Fatal("空地址应禁用指标服务")
	}
	if srv := newMetricsServer("   ", ""); srv != nil {
		t.Fatal("空白地址应禁用指标服务")
	}
}

func TestMetricsServerWithoutToken(t *testing.T) {
	srv := newMetricsServer(":9091", "")
	if srv == nil {
		t.Fatal("非空地址应创建指标服务")
	}
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("无令牌时 /metrics 应 200，实际 %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "go_goroutines") {
		t.Fatal("指标响应应含运行时指标")
	}
	w = httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("health 应 200，实际 %d", w.Code)
	}
}

func TestMetricsServerRequiresBearerToken(t *testing.T) {
	srv := newMetricsServer(":9091", "s3cr3t")
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("缺令牌应 401，实际 %d", w.Code)
	}
	if w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("401 应带 WWW-Authenticate: Bearer")
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer s3cr3t")
	w = httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("正确令牌应 200，实际 %d", w.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	w = httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("错误令牌应 401，实际 %d", w.Code)
	}
}

func TestIsServerClosed(t *testing.T) {
	if !isServerClosed(http.ErrServerClosed) {
		t.Fatal("ErrServerClosed 应识别为正常关闭")
	}
	if isServerClosed(nil) || isServerClosed(errors.New("boom")) {
		t.Fatal("其它错误不应识别为正常关闭")
	}
}
