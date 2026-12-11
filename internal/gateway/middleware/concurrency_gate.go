package middleware

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/observability/metrics"
)

var gateInflight = metrics.ConcurrencyGateInFlight.With()

// WithConcurrencyGate 限制同时进入数据面的请求数。
//
// 语义：
//   - maxConcurrent <= 0 时直通（保持旧行为，默认关闭）。
//   - 获取信号量最多等待 queueTimeout，超时立即 503 + Retry-After。
//   - 运维端点（/health、/ready、/metrics、公开配置）不受闸门影响。
//   - 错误体按路径输出 OpenAI / Anthropic 兼容格式，便于 SDK 解析。
func WithConcurrencyGate(maxConcurrent int, queueTimeout time.Duration) func(http.Handler) http.Handler {
	if maxConcurrent <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	if queueTimeout < 0 {
		queueTimeout = 0
	}
	sem := make(chan struct{}, maxConcurrent)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isGateExemptPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			timer := time.NewTimer(queueTimeout)
			select {
			case sem <- struct{}{}:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
			case <-timer.C:
				metrics.ConcurrencyGateRejectedTotal.With("queue_timeout").Inc()
				writeGateOverload(w, r)
				return
			case <-r.Context().Done():
				timer.Stop()
				return
			}

			gateInflight.Inc()
			defer func() {
				<-sem
				gateInflight.Dec()
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func isGateExemptPath(path string) bool {
	switch {
	case path == "/health", path == "/ready", path == "/metrics":
		return true
	case strings.HasPrefix(path, "/api/v1/config/public"):
		return true
	default:
		return false
	}
}

func writeGateOverload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", "1")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)

	if strings.HasPrefix(r.URL.Path, "/v1/messages") {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type": "error",
			"error": map[string]any{
				"type":    "api_error",
				"message": "server overloaded: maximum concurrent requests reached",
			},
		})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": "server overloaded: maximum concurrent requests reached",
			"type":    "server_error",
			"param":   nil,
			"code":    "server_error",
		},
	})
}
