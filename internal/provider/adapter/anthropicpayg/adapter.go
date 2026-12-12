// Package anthropicpayg implements an outbound Provider for Anthropic's
// official Messages API. Unlike every other cloud adapter in this project it
// speaks the Anthropic-native protocol (POST /v1/messages, x-api-key and
// anthropic-version headers) instead of OpenAI Chat Completions.
//
// The gateway ingress compatibility endpoint POST /v1/messages is a separate
// concern: it lets Anthropic SDK clients talk to ModelFlow. This adapter is
// what ModelFlow calls when the router selects an Anthropic model upstream.
package anthropicpayg

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

const (
	// anthropicVersion is the required API version header.
	anthropicVersion = "2023-06-01"
	// defaultMaxTokens is used when the caller omits max_tokens. Anthropic
	// requires the field, so we must supply a usable value.
	defaultMaxTokens = 4096
	// probeModel is a low-cost, generally available model for credential probes.
	probeModel = "claude-haiku-4-5-20251001"
	// maxModelsPages bounds pagination of GET /v1/models.
	maxModelsPages = 10
)

// Adapter implements iface.Provider for Anthropic's official API.
type Adapter struct {
	name         string
	baseURL      string
	httpClient   *http.Client
	staticModels []types.Model
}

// New creates an Anthropic official API adapter.
func New(baseURL string, timeout time.Duration) *Adapter {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = types.AnthropicPaygBaseURL
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &Adapter{
		name:         string(types.ProviderTypeAnthropicPayg),
		baseURL:      strings.TrimRight(baseURL, "/"),
		httpClient:   platform.NewHTTPClient(timeout),
		staticModels: types.AnthropicPaygModels(),
	}
}

// Name returns the provider type identifier.
func (a *Adapter) Name() string { return a.name }

// --- wire types (Anthropic Messages API) ---

type wireMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type wireTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

type wireRequest struct {
	Model       string        `json:"model"`
	Messages    []wireMessage `json:"messages"`
	System      string        `json:"system,omitempty"`
	MaxTokens   int           `json:"max_tokens"`
	Temperature *float64      `json:"temperature,omitempty"`
	TopP        *float64      `json:"top_p,omitempty"`
	Stream      bool          `json:"stream,omitempty"`
	Tools       []wireTool    `json:"tools,omitempty"`
	ToolChoice  any           `json:"tool_choice,omitempty"`
}

type wireTextBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// tool_use blocks are rendered as readable markers (see renderContent).
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type wireUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens,omitempty"`
}

type wireResponse struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Role       string          `json:"role"`
	Model      string          `json:"model"`
	Content    []wireTextBlock `json:"content"`
	StopReason string          `json:"stop_reason"`
	Usage      wireUsage       `json:"usage"`
	Error      *wireError      `json:"error,omitempty"`
}

type wireError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// --- request conversion ---

// buildRequest converts the unified ProviderRequest into an Anthropic
// Messages request. Notable differences from OpenAI:
//   - system messages move to the top-level `system` field;
//   - roles must be user/assistant, so tool results are rendered as text;
//   - max_tokens is mandatory;
//   - temperature and top_p should not both be set, so top_p is dropped when
//     temperature is explicitly provided;
//   - tools use `input_schema` and tool_choice uses "any"/"tool" instead of
//     "required"/"function".
//
// Extended thinking is intentionally not enabled: Anthropic's `thinking`
// field only accepts "enabled" plus a budget, and enabling it would consume
// the output budget and risk empty content for small max_tokens requests.
func buildRequest(req types.ProviderRequest, stream bool) wireRequest {
	out := wireRequest{
		Model:       req.Model,
		Stream:      stream,
		Temperature: req.Temperature,
		MaxTokens:   defaultMaxTokens,
	}
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		out.MaxTokens = *req.MaxTokens
	}
	if req.Temperature == nil {
		out.TopP = req.TopP
	}

	var systemParts []string
	var messages []wireMessage
	for _, m := range req.Messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		switch role {
		case "system", "developer":
			if m.Content != "" {
				systemParts = append(systemParts, m.Content)
			}
			continue
		case "assistant":
			// keep as-is
		case "tool", "function":
			// The unified request has no tool_call_id, so preserve the result
			// as a readable user-side marker instead of dropping it.
			role = "user"
		default:
			role = "user"
		}
		text := m.Content
		if role == "user" && (strings.EqualFold(m.Role, "tool") || strings.EqualFold(m.Role, "function")) {
			text = "[tool_result content=" + text + "]"
		}
		if text == "" {
			continue
		}
		if len(messages) > 0 && messages[len(messages)-1].Role == role {
			// Anthropic historically required alternating roles; merging
			// consecutive same-role messages is safe on current versions too.
			messages[len(messages)-1].Content += "\n\n" + text
			continue
		}
		messages = append(messages, wireMessage{Role: role, Content: text})
	}
	// Anthropic requires the first message to be from the user.
	if len(messages) > 0 && messages[0].Role != "user" {
		messages = append([]wireMessage{{Role: "user", Content: "继续。"}}, messages...)
	}
	out.System = strings.Join(systemParts, "\n\n")
	out.Messages = messages

	for _, t := range req.Tools {
		if t.Function.Name == "" {
			continue
		}
		schema, err := json.Marshal(t.Function.Parameters)
		if err != nil || string(schema) == "null" {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out.Tools = append(out.Tools, wireTool{
			Name:        t.Function.Name,
			Description: t.Function.Description,
			InputSchema: schema,
		})
	}
	out.ToolChoice = convertToolChoice(req.ToolChoice)
	return out
}

// convertToolChoice maps OpenAI-style tool_choice to Anthropic's values.
func convertToolChoice(raw any) any {
	switch v := raw.(type) {
	case nil:
		return nil
	case string:
		switch v {
		case "required":
			return "any"
		case "none", "auto":
			return v
		default:
			return nil
		}
	case map[string]any:
		// OpenAI: {"type":"function","function":{"name":"x"}}
		if fn, ok := v["function"].(map[string]any); ok {
			if name, ok := fn["name"].(string); ok && name != "" {
				return map[string]any{"type": "tool", "name": name}
			}
		}
		if name, ok := v["name"].(string); ok && name != "" {
			return map[string]any{"type": "tool", "name": name}
		}
	}
	return nil
}

// --- response conversion ---

func renderContent(blocks []wireTextBlock) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		case "tool_use":
			input := string(b.Input)
			if input == "" {
				input = "{}"
			}
			parts = append(parts, fmt.Sprintf("[tool_use id=%s name=%s input=%s]", b.ID, b.Name, input))
		default:
			// thinking / redacted_thinking blocks are deliberately omitted:
			// they are internal reasoning, not the assistant's answer.
		}
	}
	return strings.Join(parts, "\n")
}

// mapStopReason maps Anthropic stop reasons to the OpenAI-style finish
// reasons expected by the rest of the pipeline.
func mapStopReason(reason string) string {
	switch strings.ToLower(reason) {
	case "max_tokens":
		return "length"
	case "tool_use":
		return "tool_calls"
	case "stop_sequence", "end_turn", "":
		return "stop"
	default:
		return "stop"
	}
}

func usageOf(u wireUsage) (input, cached, output, total int) {
	// Anthropic reports input_tokens excluding cache traffic. The cost model
	// treats cached tokens as a subset of input tokens, so add both cache
	// buckets into InputTokens and expose only cache reads as CachedTokens.
	input = u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
	cached = u.CacheReadInputTokens
	output = u.OutputTokens
	total = input + output
	return
}

// --- Execute ---

func (a *Adapter) Execute(ctx context.Context, req types.ProviderRequest, creds iface.Credentials) (*types.ProviderResult, error) {
	start := time.Now()
	body, err := json.Marshal(buildRequest(req, false))
	if err != nil {
		return nil, wrapErr(a.name+": marshal request", err)
	}
	var resp *http.Response
	err = retry.Do(ctx, retry.DefaultPolicy(), func() error {
		httpReq, e := a.newRequest(ctx, "POST", "/messages", body, creds)
		if e != nil {
			return e
		}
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

	var decoded wireResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return nil, wrapErr(a.name+": decode response", err)
	}
	if decoded.Error != nil {
		return nil, a.mapAPIError(decoded.Error)
	}

	in, cached, out, total := usageOf(decoded.Usage)
	result := &types.ProviderResult{
		Content:        renderContent(decoded.Content),
		FinishReason:   mapStopReason(decoded.StopReason),
		InputTokens:    in,
		OutputTokens:   out,
		TotalTokens:    total,
		CachedTokens:   cached,
		TokenPrecision: "PRECISE_PROVIDER",
		LatencyMs:      time.Since(start).Milliseconds(),
	}
	return result, nil
}

// --- ExecuteStream ---

func (a *Adapter) ExecuteStream(ctx context.Context, req types.ProviderRequest, creds iface.Credentials, chunkCh chan<- *types.StreamChunk) error {
	defer close(chunkCh)

	body, err := json.Marshal(buildRequest(req, true))
	if err != nil {
		return wrapErr(a.name+": marshal stream request", err)
	}
	var resp *http.Response
	err = retry.Do(ctx, retry.DefaultPolicy(), func() error {
		httpReq, e := a.newRequest(ctx, "POST", "/messages", body, creds)
		if e != nil {
			return e
		}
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

	var (
		eventType    string
		dataLines    []string
		inputTokens  int
		cachedTokens int
		outputTokens int
		stopReason   string
		finished     bool
	)
	flush := func() error {
		if len(dataLines) == 0 {
			eventType = ""
			return nil
		}
		payload := []byte(strings.Join(dataLines, "\n"))
		event := eventType
		eventType, dataLines = "", nil
		if event == "" {
			// Proxies occasionally strip the event: line; the payload's own
			// `type` field is identical to the event name in Anthropic SSE.
			event = eventTypeFor(payload, "")
		}

		switch event {
		case "message_start":
			var ev struct {
				Message struct {
					Usage wireUsage `json:"usage"`
				} `json:"message"`
			}
			if err := json.Unmarshal(payload, &ev); err == nil {
				in, cached, _, _ := usageOf(ev.Message.Usage)
				inputTokens, cachedTokens = in, cached
			}
			return nil
		case "content_block_delta":
			var ev struct {
				Delta struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"delta"`
			}
			if err := json.Unmarshal(payload, &ev); err == nil && ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{Delta: ev.Delta.Text}) {
					return ctx.Err()
				}
			}
			return nil
		case "message_delta":
			var ev struct {
				Delta struct {
					StopReason string `json:"stop_reason"`
				} `json:"delta"`
				Usage wireUsage `json:"usage"`
			}
			if err := json.Unmarshal(payload, &ev); err == nil {
				if ev.Delta.StopReason != "" {
					stopReason = ev.Delta.StopReason
				}
				// message_delta.usage.output_tokens is cumulative for the message.
				outputTokens = ev.Usage.OutputTokens
			}
			return nil
		case "message_stop":
			if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{
				FinishReason: mapStopReason(stopReason),
				InputTokens:  inputTokens,
				OutputTokens: outputTokens,
				CachedTokens: cachedTokens,
				Final:        true,
			}) {
				return ctx.Err()
			}
			finished = true
			return nil
		case "error":
			var ev wireError
			if err := json.Unmarshal(payload, &ev); err == nil {
				return a.mapAPIError(&ev)
			}
			return apperrors.New(apperrors.ErrProviderUnavailable, a.name+": upstream stream error", nil)
		default:
			// ping, content_block_start/stop, input_json_delta: ignored.
			return nil
		}
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := scanner.Text()
		// Anthropic SSE separates events with a blank line.
		if strings.TrimSpace(line) == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := scanner.Err(); err != nil {
		return wrapErr(a.name+": stream read", err)
	}
	if err := flush(); err != nil {
		return err
	}
	// Some proxies omit the terminal message_stop; still close the stream with
	// a final chunk so callers always receive one. Do not duplicate it when the
	// upstream already emitted message_stop.
	if !finished {
		if !types.SendStreamChunk(ctx, chunkCh, &types.StreamChunk{
			FinishReason: mapStopReason(stopReason),
			InputTokens:  inputTokens,
			OutputTokens: outputTokens,
			CachedTokens: cachedTokens,
			Final:        true,
		}) {
			return ctx.Err()
		}
	}
	return nil
}

// eventTypeFor returns the declared event type. It accepts an optional
// fallback so payloads without an `event:` line can still be classified by
// their `type` field.
func eventTypeFor(payload []byte, fallback string) string {
	if fallback != "" {
		return fallback
	}
	var probe struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(payload, &probe); err == nil && probe.Type != "" {
		return probe.Type
	}
	return ""
}

// --- HealthCheck ---

func (a *Adapter) HealthCheck(ctx context.Context, creds iface.Credentials) (*types.HealthCheckResult, error) {
	start := time.Now()
	body, err := json.Marshal(wireRequest{
		Model:     probeModel,
		Messages:  []wireMessage{{Role: "user", Content: "hi"}},
		MaxTokens: 1,
	})
	if err != nil {
		return &types.HealthCheckResult{
			Status: types.HealthUnhealthy, Error: err.Error(), CheckedAt: time.Now(),
		}, nil
	}
	httpReq, err := a.newRequest(ctx, "POST", "/messages", body, creds)
	if err != nil {
		return &types.HealthCheckResult{
			Status: types.HealthUnhealthy, Error: err.Error(), CheckedAt: time.Now(),
		}, nil
	}
	resp, err := a.httpClient.Do(httpReq)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return &types.HealthCheckResult{
			Status: types.HealthUnhealthy, LatencyMs: latency, Error: err.Error(), CheckedAt: time.Now(),
		}, nil
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return &types.HealthCheckResult{
			Status: types.HealthDegraded, LatencyMs: latency,
			Error: "auth failed (" + sanitizeUpstreamText(string(respBody)) + ")", CheckedAt: time.Now(),
		}, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return &types.HealthCheckResult{Status: types.HealthHealthy, LatencyMs: latency, CheckedAt: time.Now()}, nil
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		// The request reached the business layer: credentials were accepted
		// even if the probe model or a parameter is not available.
		return &types.HealthCheckResult{Status: types.HealthHealthy, LatencyMs: latency, CheckedAt: time.Now()}, nil
	default:
		return &types.HealthCheckResult{
			Status: types.HealthDegraded, LatencyMs: latency,
			Error: fmt.Sprintf("status %d (%s)", resp.StatusCode, sanitizeUpstreamText(string(respBody))), CheckedAt: time.Now(),
		}, nil
	}
}

// --- ListModels ---

func (a *Adapter) ListModels(ctx context.Context, creds iface.Credentials) ([]types.Model, error) {
	models, err := a.listModelsLive(ctx, creds)
	if err == nil && len(models) > 0 {
		return models, nil
	}
	// Offline fallback: the built-in catalog keeps "sync models" usable for
	// accounts whose keys cannot call GET /v1/models.
	return copyModels(a.staticModels), nil
}

func (a *Adapter) listModelsLive(ctx context.Context, creds iface.Credentials) ([]types.Model, error) {
	var out []types.Model
	afterID := ""
	for page := 0; page < maxModelsPages; page++ {
		path := "/models"
		if afterID != "" {
			path += "?after_id=" + urlQueryEscape(afterID)
		}
		httpReq, err := a.newRequest(ctx, "GET", path, nil, creds)
		if err != nil {
			return nil, err
		}
		resp, err := a.httpClient.Do(httpReq)
		if err != nil {
			return nil, toProviderErr(a.name, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, a.handleHTTPError(resp.StatusCode, body, resp.Header)
		}
		var decoded struct {
			Data []struct {
				ID            string `json:"id"`
				DisplayName   string `json:"display_name"`
				ContextWindow int    `json:"context_window"`
				Type          string `json:"type"`
			} `json:"data"`
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
		}
		if err := json.Unmarshal(body, &decoded); err != nil {
			return nil, wrapErr(a.name+": decode models", err)
		}
		for _, m := range decoded.Data {
			if m.ID == "" || (m.Type != "" && m.Type != "model") {
				continue
			}
			ctxWindow := m.ContextWindow
			if ctxWindow <= 0 {
				ctxWindow = 200000
			}
			name := m.DisplayName
			if name == "" {
				name = m.ID
			}
			out = append(out, types.Model{
				ID: m.ID, ExternalID: m.ID, DisplayName: name,
				ContextWindow: ctxWindow,
				Capabilities:  []string{"chat", "code", "tool_call", "json_output", "vision"},
				Enabled:       true,
			})
		}
		if !decoded.HasMore || decoded.LastID == "" || decoded.LastID == afterID {
			break
		}
		afterID = decoded.LastID
	}
	return out, nil
}

func copyModels(src []types.Model) []types.Model {
	out := make([]types.Model, len(src))
	for i, m := range src {
		out[i] = m
		out[i].Capabilities = append([]string(nil), m.Capabilities...)
	}
	return out
}

// --- shared helpers ---

func (a *Adapter) newRequest(ctx context.Context, method, path string, body []byte, creds iface.Credentials) (*http.Request, error) {
	base := strings.TrimRight(a.baseURL, "/")
	if override := strings.TrimRight(creds.BaseURL, "/"); override != "" {
		base = override
	}
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return nil, wrapErr(a.name+": build request", err)
	}
	req.Header.Set("x-api-key", creds.APIKey)
	req.Header.Set("anthropic-version", anthropicVersion)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// upstreamErrorLimit is the maximum number of bytes of upstream error text
// allowed into logs/responses (avoiding credential leaks and prompt echo).
const upstreamErrorLimit = 256

var (
	reSkKey      = regexp.MustCompile(`(?i)sk-ant-[A-Za-z0-9._\-]{4,}`)
	reWhitespace = regexp.MustCompile(`[\r\n\t]+`)
)

// sanitizeUpstreamText 清洗上游错误文本后再写入日志/响应，避免泄露凭据或回显 prompt。
func sanitizeUpstreamText(s string) string {
	s = reSkKey.ReplaceAllString(s, "[REDACTED]")
	s = reWhitespace.ReplaceAllString(s, " ")
	if len(s) > upstreamErrorLimit {
		s = s[:upstreamErrorLimit]
	}
	return strings.TrimSpace(s)
}

func (a *Adapter) handleHTTPError(statusCode int, body []byte, hdr http.Header) error {
	var err error
	var apiErr wireError
	if e := json.Unmarshal(body, &apiErr); e == nil && apiErr.Type != "" {
		err = a.mapAPIError(&apiErr)
	} else {
		safe := sanitizeUpstreamText(string(body))
		switch statusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			err = apperrors.New(apperrors.ErrAuthFailed, a.name+": auth failed", nil)
		case http.StatusNotFound:
			err = apperrors.New(apperrors.ErrModelNotFound, a.name+": model or endpoint not found", nil)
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

func (a *Adapter) mapAPIError(e *wireError) error {
	msg := sanitizeUpstreamText(e.Message)
	switch {
	case strings.Contains(e.Type, "authentication") || strings.Contains(e.Type, "permission"):
		return apperrors.New(apperrors.ErrAuthFailed, a.name+": authentication failed", nil)
	case strings.Contains(e.Type, "rate_limit"):
		return apperrors.New(apperrors.ErrProviderRateLimited, a.name+": rate limited", nil)
	case strings.Contains(e.Type, "not_found"):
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

func urlQueryEscape(s string) string {
	// Model IDs used by after_id are opaque ASCII identifiers. Avoid pulling
	// net/url into the hot path for the common case, but escape the few chars
	// that would break a query string.
	r := strings.NewReplacer(" ", "%20", "&", "%26", "=", "%3D", "?", "%3F", "#", "%23")
	return r.Replace(s)
}

// --- auto-registration via init() ---

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeAnthropicPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		timeout := 120 * time.Second
		if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
			timeout = time.Duration(t) * time.Second
		}
		return New(cfg.BaseURL, timeout), nil
	})
}
