// Package openai_compatible implements a generic Provider adapter for any
// OpenAI Chat Completions protocol-compatible service (Anthropic bridge,
// local LLMs with OpenAI API layer, private deployments, etc.).
package openai_compatible

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/platform"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/retry"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// Adapter implements Provider for OpenAI-compatible services.
type Adapter struct {
	name         string // custom provider name, defaults to "openai_compatible"
	baseURL      string // e.g. "https://api.openai.com/v1"
	httpClient   *http.Client
	mutator      func(map[string]any, types.ProviderRequest)
	healthProbe  HealthProbeConfig
	staticModels []types.Model // built-in catalog for gateways without GET /models
}

// HealthProbeConfig configures how the adapter verifies provider credentials.
// Some OpenAI-compatible gateways (e.g. Volcengine Ark Agent/Coding Plan) do
// not implement GET /models, so their adapters opt into a chat-completions
// probe instead. The zero value keeps the historical GET /models behaviour.
type HealthProbeConfig struct {
	useChat      bool
	model        string // model id used by the chat probe
	staticModels []types.Model
}

// New creates a generic OpenAI-compatible adapter.
// Provide the full base URL (without trailing slash).
func New(baseURL string, timeout time.Duration) *Adapter {
	return NewWithName("openai_compatible", baseURL, timeout)
}

// NewWithName creates an OpenAI-compatible adapter with a custom provider name.
// Used by OpenAI and DeepSeek adapters which share the same protocol.
func NewWithName(name, baseURL string, timeout time.Duration) *Adapter {
	return NewWithNameAndBodyMutator(name, baseURL, timeout, nil)
}

// NewWithNameAndBodyMutator creates an adapter that can rewrite the serialized
// request body per request. It is used by plan-specific adapters whose upstream
// uses non-standard top-level fields (e.g. Bailian's enable_thinking) instead
// of the generic thinking control.
func NewWithNameAndBodyMutator(name, baseURL string, timeout time.Duration, mutator func(map[string]any, types.ProviderRequest)) *Adapter {
	return NewWithOptions(name, baseURL, timeout, mutator, HealthProbeConfig{})
}

// NewWithOptions is the most general constructor. A non-zero healthProbe makes
// HealthCheck use POST /chat/completions (with the given probe model) instead
// of GET /models, for gateways that do not expose a models endpoint.
func NewWithOptions(name, baseURL string, timeout time.Duration, mutator func(map[string]any, types.ProviderRequest), probe HealthProbeConfig) *Adapter {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	baseURL = strings.TrimRight(baseURL, "/")
	// Fallback: a plain openai_compatible provider pointed at an Ark subscription
	// endpoint also lacks GET /models. Detect the URL so those providers don't
	// get a false 401 even when the user picked the generic type.
	if !probe.useChat && isArkPlanEndpoint(baseURL) {
		probe = ChatHealthProbe(planProbeModel)
	}
	// The same gateways do not expose a model list either. Use the documented
	// built-in catalog so "sync models" still registers the plan's models.
	staticModels := probe.staticModels
	if isArkPlanEndpoint(baseURL) && len(staticModels) == 0 {
		staticModels = types.VolcPlanModels()
	}
	return &Adapter{
		name:         name,
		baseURL:      baseURL,
		httpClient:   platform.NewHTTPClient(timeout),
		mutator:      mutator,
		healthProbe:  probe,
		staticModels: staticModels,
	}
}

const planProbeModel = "ark-code-latest"

// isArkPlanEndpoint detects Volcengine Ark Agent/Coding Plan base URLs, whose
// gateways do not implement GET /models.
func isArkPlanEndpoint(baseURL string) bool {
	lower := strings.ToLower(baseURL)
	return strings.Contains(lower, "/api/plan/v3") || strings.Contains(lower, "/api/coding/v3")
}

// ChatHealthProbe returns a HealthProbeConfig that verifies credentials via a
// minimal chat-completions call using the provided model id.
func ChatHealthProbe(model string) HealthProbeConfig {
	return HealthProbeConfig{useChat: true, model: model}
}

// WithStaticModels attaches a built-in model catalog to the health probe config.
// Plan adapters pass this so their custom (non-official) proxy URLs still list
// models without hitting GET /models.
func (c HealthProbeConfig) WithStaticModels(models []types.Model) HealthProbeConfig {
	c.staticModels = models
	return c
}

// Name returns the provider type identifier.
func (a *Adapter) Name() string { return a.name }

// BaseURL returns the configured endpoint (after trailing-slash trimming).
// Exposed for diagnostics and adapter wrapper tests.
func (a *Adapter) BaseURL() string { return a.baseURL }

// --- Execute (non-streaming) ---

type chatRequest struct {
	Model          string                `json:"model"`
	Messages       []chatMessage         `json:"messages"`
	Temperature    *float64              `json:"temperature,omitempty"`
	TopP           *float64              `json:"top_p,omitempty"`
	MaxTokens      *int                  `json:"max_tokens,omitempty"`
	Stream         bool                  `json:"stream"`
	Tools          []chatTool            `json:"tools,omitempty"`
	ToolChoice     any                   `json:"tool_choice,omitempty"`
	ResponseFormat *types.ResponseFormat `json:"response_format,omitempty"`
	// Thinking 控制推理模型的思考阶段（火山方舟 / DeepSeek V3.1+ / 豆包等）。
	// 仅当目标模型声明 supports_reasoning 时发送；pointer 以精确区分"省略"与"显式关闭"。
	Thinking *thinkingControl `json:"thinking,omitempty"`
}

// thinkingControl 是 OpenAI 兼容推理模型的思考开关。
// 官方文档：火山方舟 `thinking:{"type":"disabled"}` 关闭深度思考，
// 使 max_tokens 全部用于正文，避免思考吃满预算导致 content 为空。
type thinkingControl struct {
	Type string `json:"type"` // "enabled" | "disabled"
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Name    string `json:"name,omitempty"`
}

type chatTool struct {
	Type     string   `json:"type"`
	Function chatFunc `json:"function"`
}

type chatFunc struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters,omitempty"`
}

// chatUsage 兼容 OpenAI prompt_tokens_details.cached_tokens、部分网关的顶层
// cached_tokens，以及 Anthropic 风格的 cache_read_input_tokens。
type chatUsage struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	TotalTokens         int `json:"total_tokens"`
	PromptTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CachedTokens         int `json:"cached_tokens"`
	CacheReadInputTokens int `json:"cache_read_input_tokens"`
}

// cachedTokens 返回上游报告的缓存命中输入 Token。
func (u *chatUsage) cached() int {
	if u == nil {
		return 0
	}
	if u.PromptTokensDetails != nil && u.PromptTokensDetails.CachedTokens > 0 {
		return u.PromptTokensDetails.CachedTokens
	}
	if u.CachedTokens > 0 {
		return u.CachedTokens
	}
	return u.CacheReadInputTokens
}

type chatResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *chatUsage `json:"usage"`
	Error *apiError  `json:"error,omitempty"`
}

type apiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
}

func (a *Adapter) Execute(ctx context.Context, req types.ProviderRequest, creds iface.Credentials) (*types.ProviderResult, error) {
	start := time.Now()

	body, err := a.marshalChatRequest(req, false)
	if err != nil {
		return nil, wrapErr(a.name+": marshal request", err)
	}
	// 出站重试只在拿到 200 响应之前发生：拿到响应体后不再重试，
	// 避免重复计费或非幂等副作用。每次尝试重建 request body。
	var resp *http.Response
	err = retry.Do(ctx, retry.DefaultPolicy(), func() error {
		httpReq, e := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/chat/completions", bytes.NewReader(body))
		if e != nil {
			return wrapErr(a.name+": build request", e)
		}
		a.applyAuth(httpReq, creds)
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json")
		r, e := a.httpClient.Do(httpReq)
		if e != nil {
			return toProviderErr(a.name, e)
		}
		if r.StatusCode != http.StatusOK {
			errorBody, _ := io.ReadAll(r.Body)
			_ = r.Body.Close()
			return a.handleHTTPError(r.StatusCode, errorBody, r.Header)
		}
		resp = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	var chatResp chatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return nil, wrapErr(a.name+": decode response", err)
	}

	if chatResp.Error != nil {
		return nil, a.mapAPIError(chatResp.Error)
	}

	if len(chatResp.Choices) == 0 {
		return nil, apperrors.New(apperrors.ErrProviderUnavailable, a.name+": no choices in response", nil)
	}

	content := chatResp.Choices[0].Message.Content
	finishReason := chatResp.Choices[0].FinishReason

	result := &types.ProviderResult{
		Content:        content,
		FinishReason:   finishReason,
		TokenPrecision: "PRECISE_PROVIDER",
		LatencyMs:      time.Since(start).Milliseconds(),
	}

	if chatResp.Usage != nil {
		result.InputTokens = chatResp.Usage.PromptTokens
		result.OutputTokens = chatResp.Usage.CompletionTokens
		result.TotalTokens = chatResp.Usage.TotalTokens
		result.CachedTokens = chatResp.Usage.cached()
	} else {
		result.TokenPrecision = "ESTIMATED"
	}

	return result, nil
}

// --- ExecuteStream ---

type streamChunk struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int          `json:"index"`
		Delta        *streamDelta `json:"delta"`
		FinishReason *string      `json:"finish_reason"`
	} `json:"choices"`
	Usage *chatUsage `json:"usage,omitempty"`
	Error *apiError  `json:"error,omitempty"`
}

type streamDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

func (a *Adapter) ExecuteStream(ctx context.Context, req types.ProviderRequest, creds iface.Credentials, chunkCh chan<- *types.StreamChunk) error {
	defer close(chunkCh)

	body, err := a.marshalChatRequest(req, true)
	if err != nil {
		return wrapErr(a.name+": marshal stream request", err)
	}
	// 流式重试只在 HTTP 握手（拿到 200）之前发生；一旦开始转发 chunk
	// 就不再重试，避免重复输出与 channel 重复关闭。
	var resp *http.Response
	err = retry.Do(ctx, retry.DefaultPolicy(), func() error {
		httpReq, e := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/chat/completions", bytes.NewReader(body))
		if e != nil {
			return wrapErr(a.name+": build stream request", e)
		}
		a.applyAuth(httpReq, creds)
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "text/event-stream")
		r, e := a.httpClient.Do(httpReq)
		if e != nil {
			return toProviderErr(a.name, e)
		}
		if r.StatusCode != http.StatusOK {
			errorBody, _ := io.ReadAll(r.Body)
			_ = r.Body.Close()
			return a.handleHTTPError(r.StatusCode, errorBody, r.Header)
		}
		resp = r
		return nil
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := scanner.Text()
		if line == "" {
			continue
		}

		// SSE lines are "data: {...}"
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimPrefix(line, "data:")
		payload = strings.TrimSpace(payload)

		if payload == "[DONE]" {
			if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{Final: true}) {
				return ctx.Err()
			}
			return nil
		}

		var chunk streamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			// Skip malformed
			continue
		}

		if chunk.Error != nil {
			return a.mapAPIError(chunk.Error)
		}

		if len(chunk.Choices) == 0 {
			continue
		}

		choice := chunk.Choices[0]
		if choice.Delta != nil && choice.Delta.Content != "" {
			if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{Delta: choice.Delta.Content}) {
				return ctx.Err()
			}
		}

		if choice.FinishReason != nil && *choice.FinishReason != "" {
			finalChunk := &types.StreamChunk{
				FinishReason: *choice.FinishReason,
				Final:        true,
			}
			if chunk.Usage != nil {
				finalChunk.InputTokens = chunk.Usage.PromptTokens
				finalChunk.OutputTokens = chunk.Usage.CompletionTokens
				finalChunk.CachedTokens = chunk.Usage.cached()
			}
			if !types.SendStreamChunk(ctx, chunkCh, finalChunk) {
				return ctx.Err()
			}
			return nil
		}
	}

	if err := scanner.Err(); err != nil {
		return wrapErr(a.name+": stream read", err)
	}

	// If we get here without an explicit finish, emit a final chunk
	if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{FinishReason: "stop", Final: true}) {
		return ctx.Err()
	}
	return nil
}

// --- HealthCheck ---

func (a *Adapter) HealthCheck(ctx context.Context, creds iface.Credentials) (*types.HealthCheckResult, error) {
	start := time.Now()

	// Some gateways (Volcengine Ark Agent/Coding Plan, Bailian Token Plan) do
	// not expose GET /models; probing it yields a misleading 401. For those we
	// verify credentials against the real data-plane chat endpoint instead.
	var httpReq *http.Request
	if a.healthProbe.useChat {
		probeBody := map[string]any{
			"model":      a.healthProbe.model,
			"messages":   []chatMessage{{Role: "user", Content: "hi"}},
			"max_tokens": 1,
			"stream":     false,
		}
		// Let plan-specific adapters rewrite the probe body too. MiniMax, for
		// example, deprecated `max_tokens` in favor of `max_completion_tokens`
		// and rejects `thinking:disabled` on forced-thinking models; the probe
		// must follow the same rules as the data-plane request or health checks
		// fail spuriously.
		if a.mutator != nil {
			a.mutator(probeBody, types.ProviderRequest{Model: a.healthProbe.model})
		}
		encoded, _ := json.Marshal(probeBody)
		httpReq, _ = http.NewRequestWithContext(ctx, "POST", a.baseURL+"/chat/completions", strings.NewReader(string(encoded)))
		httpReq.Header.Set("Content-Type", "application/json")
	} else {
		// Most OpenAI-compatible services expose GET /models
		httpReq, _ = http.NewRequestWithContext(ctx, "GET", a.baseURL+"/models", nil)
	}
	a.applyAuth(httpReq, creds)

	resp, err := a.httpClient.Do(httpReq)
	latency := time.Since(start).Milliseconds()

	if err != nil {
		return &types.HealthCheckResult{
			Status:    types.HealthUnhealthy,
			LatencyMs: latency,
			Error:     err.Error(),
			CheckedAt: time.Now(),
		}, nil
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusUnauthorized {
		// Auth issue, but service itself is up
		return &types.HealthCheckResult{
			Status:    types.HealthDegraded,
			LatencyMs: latency,
			Error:     "auth failed (" + sanitizeUpstreamText(string(body)) + ")",
			CheckedAt: time.Now(),
		}, nil
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return &types.HealthCheckResult{
			Status:    types.HealthHealthy,
			LatencyMs: latency,
			CheckedAt: time.Now(),
		}, nil
	}

	// In chat-probe mode any non-401 4xx means the request reached the business
	// layer and credentials were accepted (e.g. probe model not available on
	// this particular plan). Only 5xx indicates the provider is actually down.
	if a.healthProbe.useChat && resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return &types.HealthCheckResult{
			Status:    types.HealthHealthy,
			LatencyMs: latency,
			CheckedAt: time.Now(),
		}, nil
	}

	return &types.HealthCheckResult{
		Status:    types.HealthDegraded,
		LatencyMs: latency,
		Error:     fmt.Sprintf("status %d (%s)", resp.StatusCode, sanitizeUpstreamText(string(body))),
		CheckedAt: time.Now(),
	}, nil
}

// --- ListModels ---

func (a *Adapter) ListModels(ctx context.Context, creds iface.Credentials) ([]types.Model, error) {
	// Gateways without GET /models (Ark subscription plans) expose a documented
	// fixed model set instead. Return a copy so callers cannot mutate the shared
	// catalog. Enabled is overridden to false by the sync handler anyway.
	if len(a.staticModels) > 0 {
		out := make([]types.Model, len(a.staticModels))
		for i, m := range a.staticModels {
			out[i] = m
			out[i].Capabilities = append([]string(nil), m.Capabilities...)
		}
		return out, nil
	}

	httpReq, _ := http.NewRequestWithContext(ctx, "GET", a.baseURL+"/models", nil)
	a.applyAuth(httpReq, creds)

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return nil, toProviderErr(a.name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, a.handleHTTPError(resp.StatusCode, body, resp.Header)
	}

	var respStruct struct {
		Data []struct {
			ID            string `json:"id"`
			Object        string `json:"object"`
			OwnedBy       string `json:"owned_by,omitempty"`
			ContextWindow int    `json:"context_window,omitempty"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&respStruct); err != nil {
		return nil, wrapErr(a.name+": decode models", err)
	}

	models := make([]types.Model, 0, len(respStruct.Data))
	for _, m := range respStruct.Data {
		if m.Object != "model" {
			continue
		}
		ctxWindow := m.ContextWindow
		if ctxWindow == 0 {
			ctxWindow = 4096
		}
		models = append(models, types.Model{
			ID:            m.ID,
			ExternalID:    m.ID,
			DisplayName:   m.ID,
			ContextWindow: ctxWindow,
			Capabilities:  []string{"chat"},
			Enabled:       true,
		})
	}
	return models, nil
}

// --- helpers ---

// cloudThinkingControl 决定是否为推理模型发送关闭思考参数。
//
// 行为（与本地 Ollama 小预算关思考对齐，但覆盖云侧特有场景）：
//   - 非推理模型：返回 nil，请求体不出现 thinking 字段（兼容所有 OpenAI 兼容服务）。
//   - 推理模型：显式 disabled。云推理模型（如 deepseek-v4-1-flash /
//     doubao-seed 思考版）思考阶段可吃满 max_tokens 导致 content 空，
//     实测 92s 白等后才由质量引擎降级到本地；关闭思考让预算全部用于正文。
//
// 之所以默认关闭而非"留思考预算"：火山方舟等 OpenAI 兼容服务对思考预算的
// 控制字段不支持透传（thinking 仅 enabled/disabled），语义最稳的是显式 disabled。
// 深度推理需求可走事后质量升级链路或显式指定非 economy 模型。
func cloudThinkingControl(req types.ProviderRequest) *thinkingControl {
	if !req.Reasoning {
		return nil
	}
	return &thinkingControl{Type: "disabled"}
}

// marshalChatRequest serializes the standard request and applies an optional
// provider-specific body rewrite before sending it upstream.
func (a *Adapter) marshalChatRequest(req types.ProviderRequest, stream bool) ([]byte, error) {
	raw, err := json.Marshal(buildChatRequest(req, stream))
	if err != nil {
		return nil, err
	}
	if a.mutator == nil {
		return raw, nil
	}
	body := map[string]any{}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	a.mutator(body, req)
	return json.Marshal(body)
}

func buildChatRequest(req types.ProviderRequest, stream bool) chatRequest {
	r := chatRequest{
		Model:          req.Model,
		Stream:         stream,
		Temperature:    req.Temperature,
		TopP:           req.TopP,
		MaxTokens:      req.MaxTokens,
		ToolChoice:     req.ToolChoice,
		ResponseFormat: req.ResponseFormat,
		Thinking:       cloudThinkingControl(req),
	}
	for _, m := range req.Messages {
		r.Messages = append(r.Messages, chatMessage{Role: m.Role, Content: m.Content, Name: m.Name})
	}
	for _, t := range req.Tools {
		r.Tools = append(r.Tools, chatTool{
			Type: t.Type,
			Function: chatFunc{
				Name:        t.Function.Name,
				Description: t.Function.Description,
				Parameters:  t.Function.Parameters,
			},
		})
	}
	return r
}

func (a *Adapter) applyAuth(req *http.Request, creds iface.Credentials) {
	// Priority 1: creds.APIKey (decrypted from DB, per-call)
	if creds.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+creds.APIKey)
		return
	}
	// Priority 2: creds.BaseURL override (already handled in NewWithName, but allow here too)
}

// upstreamErrorLimit 是拼入错误文本的上游响应体最大长度（字节）。
// 上游 4xx/5xx 的 body 可能含凭据片段、内部路径或 prompt 回显，必须截断并清洗后再上报。
const upstreamErrorLimit = 256

var (
	reBearerToken = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._\-]+`)
	reAPIKey      = regexp.MustCompile(`(?i)(sk-[A-Za-z0-9._\-]{4,})`)
	reWhitespace  = regexp.MustCompile(`[\r\n\t]+`)
)

// sanitizeUpstreamText 清洗从上游拿到的错误文本：脱敏 Bearer / sk- 凭据、
// 折叠换行、 UTF-8 安全截断到 upstreamErrorLimit。返回的字符串可安全进入日志与响应。
func sanitizeUpstreamText(s string) string {
	s = reBearerToken.ReplaceAllString(s, "Bearer [REDACTED]")
	s = reAPIKey.ReplaceAllString(s, "[REDACTED]")
	s = reWhitespace.ReplaceAllString(s, " ")
	if len(s) > upstreamErrorLimit {
		s = s[:upstreamErrorLimit]
	}
	return strings.TrimSpace(s)
}

func (a *Adapter) handleHTTPError(statusCode int, body []byte, hdr http.Header) error {
	var err error
	var apiErr apiError
	_ = json.Unmarshal(body, &apiErr)
	if apiErr.Type != "" {
		err = a.mapAPIError(&apiErr)
	} else {
		safe := sanitizeUpstreamText(string(body))
		switch statusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			err = apperrors.New(apperrors.ErrAuthFailed, a.name+": auth failed", nil)
		case http.StatusNotFound:
			err = apperrors.New(apperrors.ErrModelNotFound, a.name+": model not found", nil)
		case http.StatusTooManyRequests:
			err = apperrors.New(apperrors.ErrProviderRateLimited, a.name+": rate limited", nil)
		default:
			err = apperrors.New(apperrors.ErrProviderUnavailable,
				fmt.Sprintf("%s: upstream status=%d (%s)", a.name, statusCode, safe), nil)
		}
	}
	if statusCode == http.StatusTooManyRequests {
		if delay := retry.ParseRetryAfter(hdr); delay > 0 {
			return &retry.RetryAfterError{Cause: err, Delay: delay}
		}
	}
	return err
}

func (a *Adapter) mapAPIError(e *apiError) error {
	msg := sanitizeUpstreamText(e.Message)
	switch {
	case strings.Contains(e.Type, "rate_limit") || e.Code == "rate_limit_exceeded":
		return apperrors.New(apperrors.ErrProviderRateLimited, a.name+": rate limited", nil)
	case strings.Contains(e.Type, "auth") || strings.Contains(e.Type, "authentication"):
		return apperrors.New(apperrors.ErrAuthFailed, a.name+": authentication failed", nil)
	case strings.Contains(e.Type, "not_found") || e.Code == "model_not_found":
		return apperrors.New(apperrors.ErrModelNotFound, a.name+": model not found", nil)
	default:
		return apperrors.New(apperrors.ErrProviderUnavailable, a.name+": "+msg, nil)
	}
}

func toProviderErr(name string, err error) error {
	if err == context.Canceled || err == context.DeadlineExceeded {
		return apperrors.New(apperrors.ErrProviderTimeout, name+": "+err.Error(), err)
	}
	return apperrors.New(apperrors.ErrProviderUnavailable, name+": "+err.Error(), err)
}

func wrapErr(msg string, err error) error {
	return fmt.Errorf("%s: %w", msg, err)
}

// ValidateBaseURL ensures the base URL is valid.
func ValidateBaseURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported scheme: %s", parsed.Scheme)
	}
	return nil
}

// --- auto-registration via init() ---

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeOpenAICompatible, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		if cfg.BaseURL == "" {
			return nil, fmt.Errorf("openai_compatible provider requires base_url")
		}
		timeout := 120 * time.Second
		if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
			timeout = time.Duration(t) * time.Second
		}
		return New(cfg.BaseURL, timeout), nil
	})
}
