// Package handler provides HTTP handlers for Gateway endpoints.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/gateway/interface"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	gwtypes "github.com/modelflow/modelflow/internal/gateway/types"
	"github.com/modelflow/modelflow/internal/observability/metrics"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/version"
)

// ChatHandler handles /v1/chat/completions requests (OpenAI-compatible, no envelope).
type ChatHandler struct {
	svc iface.ChatService
}

// NewChatHandler creates a new ChatHandler with the given ChatService.
func NewChatHandler(svc iface.ChatService) *ChatHandler {
	return &ChatHandler{svc: svc}
}

// writeOpenAI writes a raw JSON response without envelope (OpenAI-compatible).
func writeOpenAI(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// writeOpenAIError writes an OpenAI-compatible error response.
func writeOpenAIError(w http.ResponseWriter, status int, code, message string) {
	writeOpenAI(w, status, map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    code,
			"param":   nil,
			"code":    code,
		},
	})
}

// ChatCompletion handles POST /v1/chat/completions.
func (h *ChatHandler) ChatCompletion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requestID := gwmw.RequestIDFromContext(ctx)
	// chatOutcome is filled as the request progresses; the deferred call records
	// exactly one series. Invalid requests stay in the "invalid"/"error" bucket.
	co := &chatOutcome{model: "invalid", outcome: "error"}
	defer func() { metrics.ChatRequestsTotal.With(co.model, co.outcome).Inc() }()

	// 1. Decode & validate request
	var chatReq iface.ChatRequest
	if err := gwmw.DecodeJSON(r, &chatReq); err != nil {
		// Status-aware: oversized chunked bodies surface as 413, not 400 (M-5).
		writeOpenAIAppError(w, err)
		return
	}
	if chatReq.Model != "" {
		co.model = metricModelLabel(chatReq.Model)
	}

	// Validate required fields
	if chatReq.Model == "" {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	if len(chatReq.Messages) == 0 {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "messages is required")
		return
	}
	for _, msg := range chatReq.Messages {
		if !gwtypes.ValidMessageRoles[msg.Role] {
			writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", fmt.Sprintf("invalid message role: %s", msg.Role))
			return
		}
	}

	// 2. Enrich with context values
	chatReq.TenantID = gwmw.TenantIDFromContext(ctx)
	chatReq.APIKeyID = gwmw.APIKeyIDFromContext(ctx)
	chatReq.RequestID = requestID

	slog.Info("chat completion request",
		"request_id", requestID,
		"model", chatReq.Model,
		"stream", chatReq.Stream,
		"messages_count", len(chatReq.Messages),
		"tenant_id", chatReq.TenantID,
	)

	// 3. Route to stream or non-stream
	if chatReq.Stream {
		h.streamCompletion(w, r, &chatReq, co)
	} else {
		h.nonStreamCompletion(w, r, &chatReq, co)
	}
}

// chatOutcome tracks a single chat request's metric labels.
type chatOutcome struct {
	model   string
	outcome string
}

// metricModelLabel 把用户输入的 model 名归一为安全的 Prometheus label（F2-10）。
// 只保留 [A-Za-z0-9._:/-]，其余字符折叠为下划线，避免换行/引号注入与基数爆炸；超长截断到 64。
func metricModelLabel(model string) string {
	var b strings.Builder
	for _, r := range model {
		if b.Len() >= 64 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '_', r == ':', r == '/', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

func (h *ChatHandler) nonStreamCompletion(w http.ResponseWriter, r *http.Request, req *iface.ChatRequest, co *chatOutcome) {
	resp, err := h.svc.ChatCompletion(r.Context(), *req)
	if err != nil {
		slog.Error("chat completion failed", "request_id", req.RequestID, "error", err)
		writeOpenAIAppError(w, err)
		return
	}

	co.outcome = "success"
	writeOpenAI(w, http.StatusOK, resp)
}

// safePublicMessage 决定哪些错误细节可以回显给客户端（F1-7）。
// 4xx 多为用户输入/凭据问题，保留稳定描述有助于调用方排错；
// 5xx 与未知错误一律泛化，避免上游响应体、内部路径或 prompt 回显泄漏。
func safePublicMessage(err error) string {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		status := appErr.HTTPStatus()
		if status >= 400 && status < 500 {
			return appErr.Message
		}
		return "internal server error"
	}
	return "internal server error"
}

// writeOpenAIAppError maps an AppError to the proper HTTP status and OpenAI error body.
func writeOpenAIAppError(w http.ResponseWriter, err error) {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		code := strings.ToLower(string(appErr.Code))
		if appErr.HTTPStatus() >= 500 {
			code = "server_error"
		}
		writeOpenAIError(w, appErr.HTTPStatus(), code, safePublicMessage(err))
		return
	}
	writeOpenAIError(w, http.StatusInternalServerError, "server_error", "internal server error")
}

// errorCodeOf extracts a stable error code from err for SSE error events.
func errorCodeOf(err error) string {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		return strings.ToLower(string(appErr.Code))
	}
	return "server_error"
}

func (h *ChatHandler) streamCompletion(w http.ResponseWriter, r *http.Request, req *iface.ChatRequest, co *chatOutcome) {
	// SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	chunkCh := make(chan *iface.ChatChunk, 8)
	errCh := make(chan error, 1)

	// Start streaming in background
	go func() {
		err := h.svc.ChatCompletionStream(r.Context(), *req, chunkCh)
		if err != nil {
			errCh <- err
		}
	}()

	for {
		select {
		case chunk, ok := <-chunkCh:
			if !ok {
				// Stream complete — send [DONE]
				co.outcome = "success"
				fmt.Fprintf(w, "data: %s\n\n", gwtypes.SSEDataDone)
				flusher.Flush()
				slog.Info("streaming completed", "request_id", req.RequestID)
				return
			}
			data, err := json.Marshal(chunk)
			if err != nil {
				slog.Error("stream chunk marshal failed", "error", err)
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()

		case err := <-errCh:
			slog.Error("stream error", "request_id", req.RequestID, "error", err)
			errResp := map[string]any{
				"code":    errorCodeOf(err),
				"message": safePublicMessage(err),
			}
			data, _ := json.Marshal(errResp)
			fmt.Fprintf(w, "event: error\ndata: %s\n\n", data)
			flusher.Flush()
			return

		case <-r.Context().Done():
			slog.Info("streaming client disconnected", "request_id", req.RequestID)
			return
		}
	}
}

// openAIModel 是 OpenAI Models API 的对象结构。
// modelflow_* 为扩展字段，标准 SDK 会忽略；context_window 早期版本已对外输出，保留兼容。
type openAIModel struct {
	ID            string   `json:"id"`
	Object        string   `json:"object"`
	Created       int64    `json:"created"`
	OwnedBy       string   `json:"owned_by"`
	Name          string   `json:"name,omitempty"`
	ContextWindow int      `json:"context_window,omitempty"`
	Capabilities  []string `json:"capabilities,omitempty"`
	ModelID       string   `json:"modelflow_model_id,omitempty"`
	Provider      string   `json:"modelflow_provider,omitempty"`
}

func toOpenAIModel(m iface.ModelInfo) openAIModel {
	created := m.CreatedAt.Unix()
	if created <= 0 {
		created = time.Now().Unix()
	}
	return openAIModel{
		ID: m.ID, Object: "model", Created: created, OwnedBy: "modelflow",
		Name: m.DisplayName, ContextWindow: m.ContextWindow, Capabilities: m.Capabilities,
		ModelID: m.RegistryID, Provider: m.ProviderName,
	}
}

// ModelsHandler handles GET /v1/models and GET /v1/models/{id}.
// catalog 为 nil 时保留 P01 演示数据，兼容未接入 Model Registry 的独立网关与单测；
// 生产由 cmd/api 注入 provider.Catalog()，读取当前租户的真实模型。
type ModelsHandler struct {
	catalog    iface.ModelQuerier
	demoModels []iface.ModelInfo
}

// NewModelsHandler creates a new ModelsHandler. catalog 可选（生产必须注入）。
func NewModelsHandler(catalog ...iface.ModelQuerier) *ModelsHandler {
	h := &ModelsHandler{
		demoModels: []iface.ModelInfo{
			// 仅保留实测可拉取并调用的本地模型；生产由 cmd/api 注入真实 Model Registry。
			{ID: "ollama/qwen3.5:9b", DisplayName: "Qwen 3.5 (9B)", ContextWindow: 128000, Capabilities: []string{"code", "tool_call", "json_output"}, Enabled: true},
		},
	}
	if len(catalog) > 0 {
		h.catalog = catalog[0]
	}
	return h
}

// SetCatalog 在 Server 组装阶段注入真实模型查询端口。
func (h *ModelsHandler) SetCatalog(c iface.ModelQuerier) { h.catalog = c }

// modelsTenant 解析请求的有效租户；平台管理员可用 ?tenant_id= 跨租户查询。
func (h *ModelsHandler) modelsTenant(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenantID, err := gwmw.ResolveTenant(r)
	if err != nil {
		writeOpenAIError(w, http.StatusForbidden, "invalid_request_error", err.Error())
		return "", false
	}
	if h.catalog != nil && tenantID == "" {
		// 真实注册表必须按租户收敛；绝不能因缺少上下文而退化为跨租户列表。
		writeOpenAIError(w, http.StatusUnauthorized, "invalid_request_error", "authentication required")
		return "", false
	}
	return tenantID, true
}

// ListModels handles GET /v1/models (OpenAI-compatible).
func (h *ModelsHandler) ListModels(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := h.modelsTenant(w, r)
	if !ok {
		return
	}

	models := h.demoModels
	if h.catalog != nil {
		var err error
		models, err = h.catalog.ListModels(r.Context(), tenantID)
		if err != nil {
			slog.Error("list models from registry failed", "tenant_id", tenantID, "error", err)
			writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "model registry unavailable")
			return
		}
	}

	// make(..., 0, n) 保证空列表输出 [] 而不是 null（OpenAI SDK 期望数组）。
	data := make([]openAIModel, 0, len(models))
	for _, m := range models {
		data = append(data, toOpenAIModel(m))
	}
	writeOpenAI(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   data,
	})
}

// GetModel handles GET /v1/models/{id} (OpenAI-compatible).
func (h *ModelsHandler) GetModel(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := h.modelsTenant(w, r)
	if !ok {
		return
	}
	modelID := r.PathValue("id")

	if h.catalog != nil {
		m, err := h.catalog.GetModel(r.Context(), tenantID, modelID)
		if err != nil {
			slog.Error("get model from registry failed", "tenant_id", tenantID, "model", modelID, "error", err)
			writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "model registry unavailable")
			return
		}
		if m == nil {
			writeOpenAIError(w, http.StatusNotFound, "invalid_request_error", "model not found: "+modelID)
			return
		}
		writeOpenAI(w, http.StatusOK, toOpenAIModel(*m))
		return
	}

	for _, m := range h.demoModels {
		if m.ID == modelID {
			writeOpenAI(w, http.StatusOK, toOpenAIModel(m))
			return
		}
	}
	writeOpenAIError(w, http.StatusNotFound, "invalid_request_error", "model not found: "+modelID)
}

// dbPinger 是 /ready 数据库探针所需的最小接口，*database.DB 天然满足。
// 用窄接口避免 gateway handler 依赖具体数据库包，也便于单测注入假实现。
type dbPinger interface {
	PingContext(ctx context.Context) error
}

// HealthHandler handles health / readiness checks.
// cfg / db 均可为 nil（测试或独立网关）；生产由 cmd/api 注入真实配置与连接池。
type HealthHandler struct {
	cfg     *config.Config
	db      dbPinger
	version string
}

// NewHealthHandler creates a new HealthHandler.
// 兼容旧调用（无参）：需要真实数据时用 NewHealthHandlerWithDeps。
func NewHealthHandler() *HealthHandler {
	return &HealthHandler{version: version.Version}
}

// NewHealthHandlerWithDeps creates a HealthHandler wired to real config / DB / build version.
func NewHealthHandlerWithDeps(cfg *config.Config, db dbPinger) *HealthHandler {
	return &HealthHandler{cfg: cfg, db: db, version: version.Version}
}

// appVersion 返回注入的构建版本；允许构建脚本通过 ldflags 覆盖 version.Version。
func (h *HealthHandler) appVersion() string {
	if h != nil && h.version != "" {
		return h.version
	}
	return version.Version
}

// Health handles GET /health. 这是存活探针：只反映进程自身，不依赖数据库。
func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	writeOpenAI(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": h.appVersion(),
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

// Ready handles GET /ready. 这是就绪探针：对数据库做一次带超时的真实 Ping。
// 数据库不可达时返回 503，供编排器/监控判断真实就绪状态。
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{"gateway": "ok"}
	status := "ready"
	httpStatus := http.StatusOK

	if h == nil || h.db == nil {
		// 未注入依赖（独立网关/单测）：明确标注未配置，而不是谎报 skipped。
		checks["database"] = "not_configured"
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := h.db.PingContext(ctx); err != nil {
			checks["database"] = "error"
			status = "not_ready"
			httpStatus = http.StatusServiceUnavailable
			slog.Warn("readiness database check failed", "error", err)
		} else {
			checks["database"] = "ok"
		}
	}
	writeOpenAI(w, httpStatus, map[string]any{
		"status":  status,
		"version": h.appVersion(),
		"checks":  checks,
	})
}

// ConfigHandler handles public config endpoint for the frontend.
// cfg 为 nil 时回退到一组保守默认（仅独立网关/单测场景）。
type ConfigHandler struct {
	cfg     *config.Config
	version string
}

// NewConfigHandler creates a new ConfigHandler.
// 兼容旧调用（无参）；生产用 NewConfigHandlerWithDeps 注入真实配置。
func NewConfigHandler() *ConfigHandler {
	return &ConfigHandler{version: version.Version}
}

// NewConfigHandlerWithDeps creates a ConfigHandler wired to real config / build version.
func NewConfigHandlerWithDeps(cfg *config.Config) *ConfigHandler {
	return &ConfigHandler{cfg: cfg, version: version.Version}
}

// PublicConfig handles GET /api/v1/config/public. 只暴露非敏感的开关状态与版本，
// features 直接读取真实 FeatureConfig，避免前端显示假值。
func (h *ConfigHandler) PublicConfig(w http.ResponseWriter, r *http.Request) {
	ver := version.Version
	if h != nil && h.version != "" {
		ver = h.version
	}
	features := map[string]bool{
		"prompt_optimization":       true,
		"structured_prompt_rewrite": true,
		"intelligent_optimizer":     true,
		"quality_engine":            true,
		"code_sandbox":              false,
		"auto_budget":               true,
		"stream_upgrade":            false,
		"judge_enabled":             false,
		"privacy_enforced":          false,
		"complexity_cloud":          true,
	}
	if h != nil && h.cfg != nil {
		f := h.cfg.Feature
		features = map[string]bool{
			"prompt_optimization":       f.PromptOptimization,
			"structured_prompt_rewrite": f.StructuredPromptRewrite,
			"intelligent_optimizer":     f.IntelligentOptimizer,
			"quality_engine":            f.QualityEngine,
			"code_sandbox":              f.CodeSandbox,
			"auto_budget":               f.AutoBudget,
			"stream_upgrade":            f.StreamUpgrade,
			"judge_enabled":             f.JudgeEnabled,
			"privacy_enforced":          f.PrivacyEnforced,
			"complexity_cloud":          f.ComplexityCloudEnabled,
		}
	}
	writeOpenAI(w, http.StatusOK, map[string]any{
		"app_name": "ModelFlow AI",
		"version":  ver,
		"features": features,
	})
}
