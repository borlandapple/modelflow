package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

func TestExecute_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}

		// Verify request body fields
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		if req["model"] != "qwen2.5:7b" {
			t.Errorf("expected model=qwen2.5:7b, got %v", req["model"])
		}
		if req["stream"] != false {
			t.Errorf("expected stream=false, got %v", req["stream"])
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"model": "qwen2.5:7b",
			"message": map[string]any{
				"role":    "assistant",
				"content": "Hello! How can I help?",
			},
			"done":              true,
			"prompt_eval_count": 15,
			"eval_count":        8,
		})
	}))
	defer server.Close()

	adapter := New(server.URL, 10*time.Second)
	req := types.ProviderRequest{
		Model: "qwen2.5:7b",
		Messages: []types.Message{
			{Role: "user", Content: "Hi"},
		},
	}

	result, err := adapter.Execute(context.Background(), req, iface.Credentials{})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if result.Content != "Hello! How can I help?" {
		t.Errorf("unexpected content: %s", result.Content)
	}
	if result.InputTokens != 15 {
		t.Errorf("expected input_tokens=15, got %d", result.InputTokens)
	}
	if result.OutputTokens != 8 {
		t.Errorf("expected output_tokens=8, got %d", result.OutputTokens)
	}
	if result.TokenPrecision != "PRECISE_PROVIDER" {
		t.Errorf("expected PRECISE_PROVIDER, got %s", result.TokenPrecision)
	}
	if result.LatencyMs < 0 {
		t.Errorf("negative latency: %d", result.LatencyMs)
	}
}

func TestExecute_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "model not found")
	}))
	defer server.Close()

	adapter := New(server.URL, 10*time.Second)
	req := types.ProviderRequest{Model: "nonexistent", Messages: []types.Message{{Role: "user", Content: "hi"}}}

	_, err := adapter.Execute(context.Background(), req, iface.Credentials{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	var appErr *apperrors.AppError
	if ok := errors.As(err, &appErr); ok {
		if appErr.Code != apperrors.ErrModelNotFound {
			t.Errorf("expected MODEL_NOT_FOUND, got %s", appErr.Code)
		}
	}
}

func TestExecuteStream_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/jsonl")
		flusher, _ := w.(http.Flusher)

		// Simulate 3 NDJSON chunks
		chunks := []map[string]any{
			{"model": "qwen2.5", "message": map[string]any{"role": "assistant", "content": "Hello "}, "done": false},
			{"model": "qwen2.5", "message": map[string]any{"content": "world!"}, "done": false},
			{"model": "qwen2.5", "done": true, "done_reason": "stop"},
		}
		for _, c := range chunks {
			json.NewEncoder(w).Encode(c)
			flusher.Flush()
		}
	}))
	defer server.Close()

	adapter := New(server.URL, 10*time.Second)
	req := types.ProviderRequest{
		Model:    "qwen2.5",
		Messages: []types.Message{{Role: "user", Content: "hi"}},
	}

	ch := make(chan *types.StreamChunk, 10)
	err := adapter.ExecuteStream(context.Background(), req, iface.Credentials{}, ch)
	if err != nil {
		t.Fatalf("ExecuteStream returned error: %v", err)
	}

	// Collect chunks
	var deltas []string
	var finalFound bool
	for chunk := range ch {
		if chunk.Delta != "" {
			deltas = append(deltas, chunk.Delta)
		}
		if chunk.Final {
			finalFound = true
			if chunk.FinishReason != "stop" {
				t.Errorf("expected finish_reason=stop, got %s", chunk.FinishReason)
			}
		}
	}

	fullContent := strings.Join(deltas, "")
	if fullContent != "Hello world!" {
		t.Errorf("expected joined deltas='Hello world!', got '%s'", fullContent)
	}
	if !finalFound {
		t.Error("final chunk not received")
	}
}

func TestHealthCheck_Healthy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]any{
				{"name": "qwen2.5:7b"},
				{"name": "llama3.1:8b"},
			},
		})
	}))
	defer server.Close()

	adapter := New(server.URL, 10*time.Second)
	result, err := adapter.HealthCheck(context.Background(), iface.Credentials{})
	if err != nil {
		t.Fatalf("HealthCheck error: %v", err)
	}

	if result.Status != types.HealthHealthy {
		t.Errorf("expected healthy, got %s", result.Status)
	}
	if len(result.AvailableModels) != 2 {
		t.Errorf("expected 2 models, got %d", len(result.AvailableModels))
	}
	if result.LatencyMs < 0 {
		t.Errorf("negative latency")
	}
}

func TestHealthCheck_Unreachable(t *testing.T) {
	adapter := New("http://127.0.0.1:1", 1*time.Second) // nothing listening
	result, err := adapter.HealthCheck(context.Background(), iface.Credentials{})
	if err != nil {
		t.Fatalf("unexpected error from HealthCheck: %v", err)
	}
	// HealthCheck returns result (not error) — test status
	if result.Status != types.HealthUnhealthy {
		t.Errorf("expected unhealthy, got %s", result.Status)
	}
	if result.Error == "" {
		t.Error("expected error message to be set")
	}
}

func TestListModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]any{
				{
					"name": "qwen2.5:7b",
					"details": map[string]any{
						"family":         "qwen2",
						"context_length": 32768,
					},
				},
				{
					"name": "llama3.1:8b",
					"details": map[string]any{
						"family":         "llama",
						"context_length": 8192,
					},
				},
			},
		})
	}))
	defer server.Close()

	adapter := New(server.URL, 10*time.Second)
	models, err := adapter.ListModels(context.Background(), iface.Credentials{})
	if err != nil {
		t.Fatalf("ListModels error: %v", err)
	}

	if len(models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(models))
	}

	if models[0].ID != "qwen2.5:7b" {
		t.Errorf("expected qwen2.5:7b, got %s", models[0].ID)
	}
	if models[0].ContextWindow != 32768 {
		t.Errorf("expected context 32768, got %d", models[0].ContextWindow)
	}
	if models[1].ContextWindow != 8192 {
		t.Errorf("expected context 8192, got %d", models[1].ContextWindow)
	}
}

func TestName(t *testing.T) {
	adapter := New("http://localhost:11434", 10*time.Second)
	if adapter.Name() != "ollama" {
		t.Errorf("expected Name='ollama', got '%s'", adapter.Name())
	}
}

// TestExecute_ReasoningSmallBudget 验证小预算推理模型：
//  1. DisableThinking 透传为 Ollama 顶层 think:false；
//  2. 响应中的 thinking 被保留到 ProviderRawResp（不污染 content）；
//  3. done_reason=length 映射为 OpenAI 兼容的 "length" 而非硬编码 "stop"。
func TestExecute_ReasoningSmallBudget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		think, ok := req["think"]
		if !ok || think != false {
			t.Errorf("expected think=false in request, got %v (present=%v)", think, ok)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"model": "qwen3.5:9b",
			"message": map[string]any{
				"role":     "assistant",
				"content":  "我是 Qwen3.5。",
				"thinking": "用户问我是谁，直接回答即可。",
			},
			"done":              true,
			"done_reason":       "length",
			"prompt_eval_count": 12,
			"eval_count":        16,
		})
	}))
	defer server.Close()

	adapter := New(server.URL, 10*time.Second)
	maxTokens := 16
	req := types.ProviderRequest{
		Model:           "qwen3.5:9b",
		Messages:        []types.Message{{Role: "user", Content: "你是谁？"}},
		MaxTokens:       &maxTokens,
		DisableThinking: true,
	}
	result, err := adapter.Execute(context.Background(), req, iface.Credentials{})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if result.Content != "我是 Qwen3.5。" {
		t.Errorf("content = %q", result.Content)
	}
	if result.FinishReason != "length" {
		t.Errorf("finish_reason = %q, want length", result.FinishReason)
	}
	if result.ProviderRawResp == nil || result.ProviderRawResp["thinking"] != "用户问我是谁，直接回答即可。" {
		t.Errorf("thinking not preserved: %#v", result.ProviderRawResp)
	}
}

func TestExecute_NoThinkFieldWhenNotDisabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		if _, ok := req["think"]; ok {
			t.Errorf("think should be absent when DisableThinking=false, got %v", req["think"])
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"model":             "llama3.1:8b",
			"message":           map[string]any{"role": "assistant", "content": "ok"},
			"done":              true,
			"done_reason":       "stop",
			"prompt_eval_count": 5,
			"eval_count":        1,
		})
	}))
	defer server.Close()

	adapter := New(server.URL, 10*time.Second)
	result, err := adapter.Execute(context.Background(), types.ProviderRequest{
		Model:    "llama3.1:8b",
		Messages: []types.Message{{Role: "user", Content: "hi"}},
	}, iface.Credentials{})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if result.FinishReason != "stop" {
		t.Errorf("finish_reason = %q, want stop", result.FinishReason)
	}
	if result.ProviderRawResp != nil {
		t.Errorf("ProviderRawResp should be nil without thinking: %#v", result.ProviderRawResp)
	}
}

func TestOllamaFinishReason(t *testing.T) {
	cases := []struct {
		reason string
		done   bool
		want   string
	}{
		{"length", true, "length"},
		{"stop", true, "stop"},
		{"load", true, "stop"},
		{"", true, "stop"},
		{"", false, ""},
	}
	for _, c := range cases {
		if got := ollamaFinishReason(c.reason, c.done); got != c.want {
			t.Errorf("ollamaFinishReason(%q,%v) = %q, want %q", c.reason, c.done, got, c.want)
		}
	}
}
