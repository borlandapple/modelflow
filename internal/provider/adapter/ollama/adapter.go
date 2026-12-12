// Package ollama implements the Provider adapter for local Ollama inference.
// See docs/04-provider/02-Ollama适配器开发规范.md
package ollama

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/platform"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// Adapter implements Provider interface for Ollama.
type Adapter struct {
	baseURL    string
	httpClient *http.Client
}

// New creates a new Ollama adapter with the given base URL.
func New(baseURL string, timeout time.Duration) *Adapter {
	if timeout <= 0 {
		timeout = 300 * time.Second
	}
	return &Adapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: platform.NewHTTPClient(timeout),
	}
}

// Name returns "ollama".
func (a *Adapter) Name() string { return "ollama" }

// --- Execute (non-streaming) ---

type ollamaChatRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Options  ollamaOptions   `json:"options,omitempty"`
	// Think 控制推理模型的思考阶段：pointer 以便精确区分"未指定"(nil，交给模型默认)
	// 与"显式关闭"(false)。Ollama 1.x 对 qwen3/deepseek-r1 等支持该顶层字段。
	Think *bool `json:"think,omitempty"`
	// Format 映射 OpenAI response_format 的 JSON 模式（json_schema 收敛为 "json"，
	// 严格 Schema 合规由质量引擎负责）。
	Format any `json:"format,omitempty"`
}

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaOptions struct {
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	NumPredict  *int     `json:"num_predict,omitempty"` // Ollama's max_tokens
}

type ollamaChatResponse struct {
	Model   string `json:"model"`
	Message struct {
		Role     string `json:"role"`
		Content  string `json:"content"`
		Thinking string `json:"thinking,omitempty"` // 推理模型的思考过程（小预算时通常吃掉全部 token）
	} `json:"message"`
	Done            bool   `json:"done"`
	DoneReason      string `json:"done_reason,omitempty"` // "stop" | "length" | "load"
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
	EvalDuration    int64  `json:"eval_duration"` // ns
}

func (a *Adapter) Execute(ctx context.Context, req types.ProviderRequest, creds iface.Credentials) (*types.ProviderResult, error) {
	start := time.Now()

	ollamaReq := ollamaChatRequest{
		Model:    req.Model,
		Messages: toOllamaMessages(req.Messages),
		Stream:   false,
		Format:   jsonFormatHint(req),
		Think:    thinkFlag(req.DisableThinking),
	}
	if req.Temperature != nil || req.TopP != nil || req.MaxTokens != nil {
		ollamaReq.Options = ollamaOptions{
			Temperature: req.Temperature,
			TopP:        req.TopP,
			NumPredict:  req.MaxTokens,
		}
	}

	body, _ := json.Marshal(ollamaReq)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/api/chat", strings.NewReader(string(body)))
	if err != nil {
		return nil, wrapErr("ollama: build request", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// Ollama is local-only — no auth headers needed, but allow override
	if creds.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+creds.APIKey)
	}

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return nil, toProviderErr(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, a.handleError(resp)
	}

	var ollamaResp ollamaChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
		return nil, wrapErr("ollama: decode response", err)
	}

	totalTokens := ollamaResp.PromptEvalCount + ollamaResp.EvalCount
	result := &types.ProviderResult{
		Content:        ollamaResp.Message.Content,
		FinishReason:   ollamaFinishReason(ollamaResp.DoneReason, ollamaResp.Done),
		InputTokens:    ollamaResp.PromptEvalCount,
		OutputTokens:   ollamaResp.EvalCount,
		TotalTokens:    totalTokens,
		TokenPrecision: "PRECISE_PROVIDER",
		LatencyMs:      time.Since(start).Milliseconds(),
	}
	// 保留思考过程供质量引擎/排障使用，但不作为用户可见的 content。
	if ollamaResp.Message.Thinking != "" {
		result.ProviderRawResp = map[string]any{
			"thinking":    ollamaResp.Message.Thinking,
			"thinking_ms": ollamaResp.EvalDuration / int64(time.Millisecond),
		}
	}
	return result, nil
}

// --- ExecuteStream ---

type ollamaStreamChunk struct {
	Model   string `json:"model"`
	Message struct {
		Role     string `json:"role"`
		Content  string `json:"content"`
		Thinking string `json:"thinking,omitempty"`
	} `json:"message"`
	Done       bool   `json:"done"`
	DoneReason string `json:"done_reason,omitempty"`
}

func (a *Adapter) ExecuteStream(ctx context.Context, req types.ProviderRequest, creds iface.Credentials, chunkCh chan<- *types.StreamChunk) error {
	defer close(chunkCh)

	start := time.Now()
	var finalContent strings.Builder

	ollamaReq := ollamaChatRequest{
		Model:    req.Model,
		Messages: toOllamaMessages(req.Messages),
		Stream:   true,
		Format:   jsonFormatHint(req),
		Think:    thinkFlag(req.DisableThinking),
	}

	body, _ := json.Marshal(ollamaReq)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/api/chat", strings.NewReader(string(body)))
	if err != nil {
		return wrapErr("ollama: build stream request", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	if creds.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+creds.APIKey)
	}

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return toProviderErr(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return a.handleError(resp)
	}

	scanner := bufio.NewScanner(resp.Body)
	// Ollama NDJSON chunks can be up to 1MB
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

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

		var chunk ollamaStreamChunk
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			// Skip malformed chunk
			continue
		}

		if chunk.Message.Content != "" {
			finalContent.WriteString(chunk.Message.Content)
			if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{
				Delta: chunk.Message.Content,
			}) {
				return ctx.Err()
			}
		}

		if chunk.Done {
			// Final chunk — rough estimate since Ollama doesn't include exact usage in stream
			totalOutput := strings.Count(finalContent.String(), " ") + 1
			if totalOutput < 1 {
				totalOutput = len(finalContent.String())
			}
			if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{
				FinishReason: ollamaFinishReason(chunk.DoneReason, chunk.Done),
				Final:        true,
				OutputTokens: totalOutput,
			}) {
				return ctx.Err()
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return wrapErr("ollama: stream read", err)
	}

	slog.Info("ollama stream completed",
		"model", req.Model,
		"latency_ms", time.Since(start).Milliseconds(),
	)
	return nil
}

// --- HealthCheck ---

func (a *Adapter) HealthCheck(ctx context.Context, _ iface.Credentials) (*types.HealthCheckResult, error) {
	start := time.Now()

	httpReq, err := http.NewRequestWithContext(ctx, "GET", a.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, wrapErr("ollama: health request build", err)
	}

	resp, err := a.httpClient.Do(httpReq)
	latency := time.Since(start).Milliseconds()

	if err != nil {
		return &types.HealthCheckResult{
			Status:    types.HealthUnhealthy,
			LatencyMs: latency,
			Error:     err.Error(),
			CheckedAt: time.Now(),
		}, nil // Not returning error — health check reports status
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return &types.HealthCheckResult{
			Status:    types.HealthDegraded,
			LatencyMs: latency,
			Error:     fmt.Sprintf("status %d: %s", resp.StatusCode, string(body)),
			CheckedAt: time.Now(),
		}, nil
	}

	var tagsResp struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &tagsResp); err == nil {
		models := make([]string, 0, len(tagsResp.Models))
		for _, m := range tagsResp.Models {
			models = append(models, m.Name)
		}
		return &types.HealthCheckResult{
			Status:          types.HealthHealthy,
			LatencyMs:       latency,
			CheckedAt:       time.Now(),
			AvailableModels: models,
		}, nil
	}

	return &types.HealthCheckResult{
		Status:    types.HealthHealthy,
		LatencyMs: latency,
		CheckedAt: time.Now(),
	}, nil
}

// --- ListModels ---

func (a *Adapter) ListModels(ctx context.Context, creds iface.Credentials) ([]types.Model, error) {
	httpReq, _ := http.NewRequestWithContext(ctx, "GET", a.baseURL+"/api/tags", nil)
	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return nil, toProviderErr(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, a.handleError(resp)
	}

	var tagsResp struct {
		Models []struct {
			Name       string `json:"name"`
			Size       int64  `json:"size"`
			ModifiedAt string `json:"modified_at"`
			Details    struct {
				Family        string `json:"family"`
				ParameterSize string `json:"parameter_size"`
				ContextLength int    `json:"context_length"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tagsResp); err != nil {
		return nil, wrapErr("ollama: decode models", err)
	}

	models := make([]types.Model, 0, len(tagsResp.Models))
	for _, m := range tagsResp.Models {
		ctxWindow := m.Details.ContextLength
		if ctxWindow == 0 {
			ctxWindow = 4096 // Ollama default
		}
		models = append(models, types.Model{
			ID:            m.Name,
			ExternalID:    m.Name,
			DisplayName:   m.Name,
			ContextWindow: ctxWindow,
			Capabilities:  inferCapabilities(m.Details.Family),
			Enabled:       true,
		})
	}
	return models, nil
}

// --- helpers ---

// thinkFlag 把应用层的 DisableThinking 转成 Ollama 顶层 think 字段。
// nil = 不发送该字段（保留模型默认推理行为）；false = 显式关闭思考。
func thinkFlag(disable bool) *bool {
	if !disable {
		return nil
	}
	v := false
	return &v
}

// ollamaFinishReason 把 Ollama 的 done_reason 映射到 OpenAI 兼容值。
// 之前硬编码 "stop" 会把「token 预算耗尽」误报为正常结束，掩盖空输出根因。
func ollamaFinishReason(doneReason string, done bool) string {
	switch doneReason {
	case "length":
		return "length"
	case "stop":
		return "stop"
	case "load":
		return "stop"
	default:
		if done {
			return "stop"
		}
		return ""
	}
}

func toOllamaMessages(msgs []types.Message) []ollamaMessage {
	out := make([]ollamaMessage, len(msgs))
	for i, m := range msgs {
		out[i] = ollamaMessage{Role: m.Role, Content: m.Content}
	}
	return out
}

func inferCapabilities(family string) []string {
	// Basic heuristic — most Ollama chat models support these
	caps := []string{"chat", "json_output"}
	switch {
	case strings.Contains(strings.ToLower(family), "qwen"):
		caps = append(caps, "code", "tool_call", "reasoning")
	case strings.Contains(strings.ToLower(family), "llama"):
		caps = append(caps, "code", "tool_call")
	case strings.Contains(strings.ToLower(family), "mistral"):
		caps = append(caps, "code", "tool_call")
	}
	return caps
}

func (a *Adapter) handleError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return apperrors.New(apperrors.ErrAuthFailed, "ollama auth failed", nil)
	case http.StatusNotFound:
		return apperrors.New(apperrors.ErrModelNotFound, "ollama: "+string(body), nil)
	case http.StatusTooManyRequests:
		return apperrors.New(apperrors.ErrProviderRateLimited, "ollama rate limited", nil)
	default:
		return apperrors.New(apperrors.ErrProviderUnavailable,
			fmt.Sprintf("ollama: status=%d body=%s", resp.StatusCode, string(body)), nil)
	}
}

func toProviderErr(err error) error {
	if err == context.Canceled || err == context.DeadlineExceeded {
		return apperrors.New(apperrors.ErrProviderTimeout, err.Error(), err)
	}
	return apperrors.New(apperrors.ErrProviderUnavailable, err.Error(), err)
}

func wrapErr(msg string, err error) error {
	return fmt.Errorf("%s: %w", msg, err)
}

// --- URL validation utility ---

// ValidateBaseURL ensures Ollama base URL is valid.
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
	service.RegisterAdapterFactory(types.ProviderTypeOllama, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		timeout := 300 * time.Second
		if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
			timeout = time.Duration(t) * time.Second
		}
		return New(cfg.BaseURL, timeout), nil
	})
}

// jsonFormatHint maps OpenAI response_format to Ollama's "format" field.
// json_schema collapses to "json"; strict schema compliance is enforced by the
// Quality Engine instead of the provider.
func jsonFormatHint(req types.ProviderRequest) any {
	if req.ResponseFormat == nil {
		return nil
	}
	switch req.ResponseFormat.Type {
	case "json_object", "json_schema":
		return "json"
	default:
		return nil
	}
}
