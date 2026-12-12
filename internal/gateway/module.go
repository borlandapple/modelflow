// Package gateway is the HTTP entry point for ModelFlow AI.
// It wires together handlers, middleware, and service dependencies.
package gateway

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/audit"
	auditsvc "github.com/modelflow/modelflow/internal/audit/service"
	"github.com/modelflow/modelflow/internal/config"
	gwhandler "github.com/modelflow/modelflow/internal/gateway/handler"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	gwservice "github.com/modelflow/modelflow/internal/gateway/service"
	"github.com/modelflow/modelflow/internal/observability/metrics"
	"github.com/modelflow/modelflow/internal/observability/tracing"
)

// Server is the fully assembled ModelFlow AI HTTP server.
type Server struct {
	cfg           *config.Config
	chatSvc       gwife.ChatService
	mux           *http.ServeMux
	httpSrv       *http.Server
	authVerifier  gwife.AuthVerifier       // Auth 模块注入；nil = 无鉴权（仅测试）
	auditWriter   auditsvc.Writer          // Audit 模块注入；nil = 不记录通用请求审计
	denialAuditor gwife.DenialAuditor      // Audit 模块注入；记录 401/403 拒绝
	modelsH       *gwhandler.ModelsHandler // /v1/models 处理器，供 UseModels 注入真实注册表
	healthH       *gwhandler.HealthHandler // /health /ready 处理器，供 UseDB 注入真实探针
	cfgH          *gwhandler.ConfigHandler // /api/v1/config/public 处理器
	metricsPath   string                   // Prometheus exposition path; empty = disabled
	tracer        *tracing.Tracer          // OTLP tracing; nil = disabled (zero overhead)
}

// UseTracer injects the OTLP tracer. Must be called before Start().
// A nil tracer keeps tracing disabled with no per-request overhead.
func (s *Server) UseTracer(t *tracing.Tracer) {
	s.tracer = t
}

// UseAudit injects the Audit module's writer and denial auditor.
// Must be called before Start().
func (s *Server) UseAudit(w auditsvc.Writer, denial gwife.DenialAuditor) {
	s.auditWriter = w
	s.denialAuditor = denial
}

// UseAuthVerifier injects the Auth module's verifier into the chain.
// Must be called before Start().
func (s *Server) UseAuthVerifier(v gwife.AuthVerifier) {
	s.authVerifier = v
}

// UseModels injects the Model Registry query port into /v1/models.
// Must be called before Start(); nil keeps the demo fallback (dev/tests).
func (s *Server) UseModels(c gwife.ModelQuerier) {
	if s.modelsH != nil {
		s.modelsH.SetCatalog(c)
	}
}

// NewServer creates a new Gateway Server with the built-in demo ChatService.
func NewServer(cfg *config.Config) *Server {
	return NewServerWithChatService(cfg, gwservice.NewChatService())
}

// DBPinger 是就绪探针所需的最小数据库接口，*database.DB 天然满足。
// 用窄接口避免 gateway 依赖具体数据库包，也便于单测注入假实现。
type DBPinger interface {
	PingContext(ctx context.Context) error
}

// NewServerWithChatService creates a Gateway Server backed by the given ChatService.
// Used by cmd/api to inject the real Provider-backed implementation.
// db 可选：注入后 /ready 会做真实数据库 Ping（生产由 cmd/api 传入连接池）。
func NewServerWithChatService(cfg *config.Config, chatSvc gwife.ChatService, db ...DBPinger) *Server {
	var pinger DBPinger
	if len(db) > 0 {
		pinger = db[0]
	}
	s := &Server{
		cfg:     cfg,
		chatSvc: chatSvc,
		mux:     http.NewServeMux(),
	}
	s.healthH = gwhandler.NewHealthHandlerWithDeps(cfg, pinger)
	s.cfgH = gwhandler.NewConfigHandlerWithDeps(cfg)
	if cfg != nil && cfg.Observability.MetricsEnabled {
		path := strings.TrimSpace(cfg.Observability.MetricsPath)
		if path == "" {
			path = "/metrics"
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		s.metricsPath = path
	}
	s.registerRoutes()
	return s
}

// registerRoutes wires all routes with middleware.
func (s *Server) registerRoutes() {
	// Handlers
	chatH := gwhandler.NewChatHandler(s.chatSvc)
	modelsH := gwhandler.NewModelsHandler()
	s.modelsH = modelsH
	// healthH / cfgH 已在构造函数中按真实依赖装配（保留 NewServer 无依赖路径的兜底）。
	if s.healthH == nil {
		s.healthH = gwhandler.NewHealthHandler()
	}
	if s.cfgH == nil {
		s.cfgH = gwhandler.NewConfigHandler()
	}

	// === Public endpoints (no auth) ===
	s.mux.Handle("GET /health", healthHandler(s.healthH.Health))
	s.mux.Handle("GET /ready", healthHandler(s.healthH.Ready))
	s.mux.Handle("GET /api/v1/config/public", configHandler(s.cfgH.PublicConfig))

	// === Prometheus metrics (P2-1) — 可配置 Bearer token 保护（F2-10） ===
	if s.metricsPath != "" {
		var mh http.Handler = metrics.Handler(nil)
		if s.cfg != nil && s.cfg.Observability.MetricsToken != "" {
			mh = requireBearerToken(mh, s.cfg.Observability.MetricsToken)
		}
		s.mux.Handle("GET "+s.metricsPath, mh)
	}

	// === OpenAI Compatible API ===
	s.mux.Handle("POST /v1/chat/completions", apiKeyRequired(chatHandler(chatH.ChatCompletion)))
	// === Anthropic Messages API (兼容层，复用同一 ChatService) ===
	anthropicH := gwhandler.NewAnthropicHandler(s.chatSvc)
	s.mux.Handle("POST /v1/messages", apiKeyRequired(chatHandler(anthropicH.Messages)))
	s.mux.Handle("GET /v1/models", apiKeyRequired(modelsHandler(modelsH.ListModels)))
	// {id...} 允许模型名包含 "/"（如 Ollama 的 dengcao/Qwen3-Reranker-4B:Q4_K_M）。
	s.mux.Handle("GET /v1/models/{id...}", apiKeyRequired(modelsHandler(modelsH.GetModel)))

	// === Management API ===
	// 各管理端点由对应模块自行注册（auth/provider/quality/router/... 的 module.go），
	// 统一挂到 s.mux 后由 buildHandlerChain 叠加 JWT 鉴权中间件，此处无遗留占位路由。

	// === 前端静态托管（一键启动形态免 nginx；web/dist 存在即启用）===
	if dist := gwhandler.ResolveWebDist(); dist != "" {
		s.mux.Handle("GET /", gwhandler.SPAHandler(dist))
	}

	slog.Info("Gateway routes registered")
}

// Start begins listening for requests (blocking).
func (s *Server) Start() error {
	s.httpSrv = &http.Server{
		Addr:         s.cfg.Server.Addr,
		Handler:      s.buildHandlerChain(),
		ReadTimeout:  s.cfg.Server.ReadTimeout,
		WriteTimeout: s.cfg.Server.WriteTimeout,
		IdleTimeout:  s.cfg.Server.IdleTimeout,
	}

	slog.Info("Gateway HTTP server listening", "addr", s.cfg.Server.Addr)
	if err := s.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("listen and serve: %w", err)
	}
	return nil
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.httpSrv != nil {
		return s.httpSrv.Shutdown(ctx)
	}
	return nil
}

// buildHandlerChain composes all global middleware.
func (s *Server) buildHandlerChain() http.Handler {
	// Middleware chain (outer → inner)
	var h http.Handler = s.mux
	h = gwmw.WithRateLimit(s.cfg.Server.RateLimitGlobal, s.cfg.Server.RateLimitPerKey)(h)
	// 全局并发闸门置于认证与审计之内、限流之外：
	// 未认证流量不会占用信号量，503 仍被审计与最外层指标观测，且不消耗令牌桶。
	h = gwmw.WithConcurrencyGate(s.cfg.Server.MaxConcurrentRequests,
		s.cfg.Server.ConcurrencyQueueTimeout)(h)
	// 审计置于 NewAuth 内层以读取 AuthContext，置于 RateLimit 外层以覆盖 429。
	if s.auditWriter != nil {
		h = audit.WithAudit(s.auditWriter)(h)
	}
	if s.authVerifier != nil {
		// NewAuth 统一认证+授权（数据面 /v1 强制，控制面 /api/v1 按 enforced 与 authz 表）。
		// 置于 CORS 之内，保证 OPTIONS 预检直通。
		h = gwmw.NewAuth(s.authVerifier, s.cfg.Security.AdminAuthEnforced, s.denialAuditor)(h)
	}
	h = gwmw.WithCORS(s.cfg.Security.CORSAllowOrigins)(h)
	h = gwmw.WithAccessLog(h)
	h = gwmw.WithRecovery(h)
	// Tracing sits inside RequestID/TraceID so the root span can read both IDs
	// from context; when disabled it returns the handler unchanged.
	h = tracing.WithTracing(s.tracer)(h)
	h = gwmw.WithTraceID(h)
	h = gwmw.WithRequestID(h)
	// Metrics observes every response status, including 401/403/429 rejections
	// and panics recovered above.
	h = metrics.WithHTTPMetrics(h)
	// Body-size cap is the outermost layer (M-5): it rejects oversized bodies
	// with 413 before any handler or audit middleware buffers them, covering
	// both the data plane (/v1/**) and control plane (/api/v1/**).
	h = gwmw.WithBodyLimit(int64(s.cfg.Server.MaxRequestBody))(h)
	return h
}

// --- handler wrapper helpers ---

func chatHandler(next http.HandlerFunc) http.HandlerFunc   { return next }
func modelsHandler(next http.HandlerFunc) http.HandlerFunc { return next }
func healthHandler(next http.HandlerFunc) http.HandlerFunc { return next }
func configHandler(next http.HandlerFunc) http.HandlerFunc { return next }

func apiKeyRequired(next http.HandlerFunc) http.HandlerFunc {
	return gwmw.RequireAuth(next)
}

// requireBearerToken 为 /metrics 等端点加静态 Bearer token 校验（F2-10）。
// 未配置 token 时不包装（保持公开，兼容既有部署）；配置后用 constant-time 比较防时序侧信道。
func requireBearerToken(next http.Handler, token string) http.Handler {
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

// Handler returns the fully assembled HTTP handler chain (for testing and embedding).
func (s *Server) Handler() http.Handler {
	return s.buildHandlerChain()
}

// Mux returns the underlying ServeMux so other modules can register their routes
// before the server starts. Must be called before Start().
func (s *Server) Mux() *http.ServeMux {
	return s.mux
}

// RunWithContext is a convenience wrapper used by cmd/api/main.go.
func RunWithContext(ctx context.Context, cfg *config.Config) error {
	srv := NewServer(cfg)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
