package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/observability/metrics"
)

// newMetricsServer 构造 Worker 的 Prometheus 指标 HTTP 服务。
// addr 为空表示禁用（返回 nil）；token 非空时对 /metrics 要求 Bearer 鉴权，
// 语义与 API 网关 requireBearerToken 一致，但避免 worker 依赖 gateway 包。
func newMetricsServer(addr, token string) *http.Server {
	if strings.TrimSpace(addr) == "" {
		return nil
	}
	mux := http.NewServeMux()
	h := metrics.Handler(metrics.Default())
	if token != "" {
		h = requireWorkerBearerToken(h, token)
	}
	mux.Handle("/metrics", h)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

func requireWorkerBearerToken(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") ||
			subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(auth, "Bearer ")), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// shutdownMetricsServer 在 worker 退出时优雅关闭指标服务。
func shutdownMetricsServer(srv *http.Server) {
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

// isServerClosed 区分正常关闭与真实故障。
func isServerClosed(err error) bool { return errors.Is(err, http.ErrServerClosed) }
