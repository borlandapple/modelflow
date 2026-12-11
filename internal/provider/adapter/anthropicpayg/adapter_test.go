package anthropicpayg

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestDefaultBaseURLAndFactory(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeAnthropicPayg); got != types.AnthropicPaygBaseURL {
		t.Fatalf("default base url = %q, want %q", got, types.AnthropicPaygBaseURL)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	if !registered[types.ProviderTypeAnthropicPayg] {
		t.Fatal("provider type anthropic_payg not registered")
	}
}

func TestBuildRequest(t *testing.T) {
	temp := 0.2
	topP := 0.9
	maxTokens := 128
	req := types.ProviderRequest{
		Model:       "claude-sonnet-5-5",
		Temperature: &temp,
		TopP:        &topP,
		MaxTokens:   &maxTokens,
		Messages: []types.Message{
			{Role: "system", Content: "You are helpful."},
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: "hi"},
			{Role: "assistant", Content: "there"},
		},
	}
	out := buildRequest(req, true)
	if out.System != "You are helpful." {
		t.Errorf("system = %q", out.System)
	}
	if len(out.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(out.Messages))
	}
	if out.Messages[1].Content != "hi\n\nthere" {
		t.Errorf("merged assistant content = %q", out.Messages[1].Content)
	}
	if out.Temperature == nil || *out.Temperature != 0.2 {
		t.Errorf("temperature = %v", out.Temperature)
	}
	if out.TopP != nil {
		t.Errorf("top_p should be dropped when temperature set, got %v", *out.TopP)
	}
	if out.MaxTokens != 128 || !out.Stream {
		t.Errorf("max_tokens=%d stream=%v", out.MaxTokens, out.Stream)
	}
	// Extended thinking must never be sent: the wire request type has no such
	// field, so marshal output cannot contain it.
	encoded, _ := json.Marshal(out)
	if strings.Contains(string(encoded), "thinking") {
		t.Errorf("unexpected thinking field: %s", encoded)
	}
}

func TestBuildRequestToolsAndToolChoice(t *testing.T) {
	maxTokens := 64
	req := types.ProviderRequest{
		Model:     "claude-opus-5",
		MaxTokens: &maxTokens,
		Messages:  []types.Message{{Role: "user", Content: "weather?"}},
		ToolChoice: map[string]any{
			"type":     "function",
			"function": map[string]any{"name": "get_weather"},
		},
	}
	req.Tools = append(req.Tools, types.Tool{Type: "function", Function: struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Parameters  any    `json:"parameters,omitempty"`
	}{
		Name: "get_weather", Description: "lookup", Parameters: map[string]any{"type": "object"},
	}})
	out := buildRequest(req, false)
	if len(out.Tools) != 1 || out.Tools[0].Name != "get_weather" {
		t.Fatalf("tools = %+v", out.Tools)
	}
	if !strings.Contains(string(out.Tools[0].InputSchema), `"object"`) {
		t.Errorf("input_schema = %s", out.Tools[0].InputSchema)
	}
	choice, ok := out.ToolChoice.(map[string]any)
	if !ok || choice["type"] != "tool" || choice["name"] != "get_weather" {
		t.Errorf("tool_choice = %v", out.ToolChoice)
	}
}

func TestConvertToolChoice(t *testing.T) {
	cases := map[string]any{
		"auto":     "auto",
		"none":     "none",
		"required": "any",
	}
	for in, want := range cases {
		if got := convertToolChoice(in); got != want {
			t.Errorf("convertToolChoice(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestExecuteUsesAnthropicProtocol(t *testing.T) {
	var gotPath, gotKey, gotVersion, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey, gotVersion = r.URL.Path, r.Header.Get("x-api-key"), r.Header.Get("anthropic-version")
		buf, _ := io.ReadAll(r.Body)
		gotBody = string(buf)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[{"type":"text","text":"hello back"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":4,"cache_creation_input_tokens":2}}`)
	}))
	defer srv.Close()

	a := New(srv.URL+"/", 3*time.Second)
	result, err := a.Execute(context.Background(), types.ProviderRequest{
		Model:    "claude-sonnet-5-5",
		Messages: []types.Message{{Role: "user", Content: "hello"}},
	}, iface.Credentials{APIKey: "sk-ant-test"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if gotPath != "/messages" || gotKey != "sk-ant-test" || gotVersion != anthropicVersion {
		t.Errorf("path=%q key=%q version=%q", gotPath, gotKey, gotVersion)
	}
	if !strings.Contains(gotBody, `"model":"claude-sonnet-5-5"`) || strings.Contains(gotBody, `/chat/completions`) {
		t.Errorf("request body = %s", gotBody)
	}
	if result.Content != "hello back" || result.FinishReason != "stop" {
		t.Errorf("result content=%q finish=%q", result.Content, result.FinishReason)
	}
	if result.InputTokens != 16 || result.CachedTokens != 4 || result.OutputTokens != 5 || result.TotalTokens != 21 {
		t.Errorf("usage = %+v", result)
	}
	if result.TokenPrecision != "PRECISE_PROVIDER" {
		t.Errorf("precision = %q", result.TokenPrecision)
	}
}

func TestRenderContentToolUse(t *testing.T) {
	blocks := []wireTextBlock{
		{Type: "text", Text: "before"},
		{Type: "tool_use", ID: "tu_1", Name: "get_weather", Input: json.RawMessage(`{"city":"sz"}`)},
		{Type: "thinking", Text: "internal"},
	}
	got := renderContent(blocks)
	if !strings.Contains(got, "before") || !strings.Contains(got, "get_weather") || strings.Contains(got, "internal") {
		t.Errorf("rendered = %q", got)
	}
	if mapStopReason("max_tokens") != "length" || mapStopReason("tool_use") != "tool_calls" {
		t.Error("stop reason mapping incorrect")
	}
}

func TestExecuteStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7,\"cache_read_input_tokens\":2}}}\n\n")
		_, _ = io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hel\"}}\n\n")
		_, _ = io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"lo\"}}\n\n")
		_, _ = io.WriteString(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n")
		_, _ = io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	a := New(srv.URL, 3*time.Second)
	chunks := make(chan *types.StreamChunk, 16)
	err := a.ExecuteStream(context.Background(), types.ProviderRequest{
		Model:    "claude-haiku-5-5",
		Messages: []types.Message{{Role: "user", Content: "hi"}},
		Stream:   true,
	}, iface.Credentials{APIKey: "sk-ant-test"}, chunks)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	var text strings.Builder
	var final *types.StreamChunk
	finalCount := 0
	for chunk := range chunks {
		if chunk.Final {
			final = chunk
			finalCount++
			continue
		}
		text.WriteString(chunk.Delta)
	}
	if finalCount != 1 {
		t.Errorf("final chunk count = %d, want 1", finalCount)
	}
	if text.String() != "hello" {
		t.Errorf("streamed text = %q", text.String())
	}
	if final == nil || final.FinishReason != "stop" || final.InputTokens != 9 || final.CachedTokens != 2 || final.OutputTokens != 3 {
		t.Errorf("final chunk = %+v", final)
	}
}

func TestHealthCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" {
			t.Errorf("health path = %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "sk-ant-test" {
			t.Errorf("missing x-api-key")
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"not_found_error","message":"model not found"}}`)
	}))
	defer srv.Close()

	a := New(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "sk-ant-test"})
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if result.Status != types.HealthHealthy {
		t.Errorf("status = %q, want healthy", result.Status)
	}
}

func TestListModelsLiveAndFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("models path = %s", r.URL.Path)
		}
		if r.Header.Get("anthropic-version") != anthropicVersion {
			t.Errorf("missing anthropic-version")
		}
		_, _ = io.WriteString(w, `{"data":[{"type":"model","id":"claude-test-model","display_name":"Test","context_window":12345}],"has_more":false,"last_id":null}`)
	}))
	defer srv.Close()

	a := New(srv.URL, 3*time.Second)
	models, err := a.ListModels(context.Background(), iface.Credentials{APIKey: "sk-ant-test"})
	if err != nil {
		t.Fatalf("list models: %v", err)
	}
	if len(models) != 1 || models[0].ExternalID != "claude-test-model" || models[0].ContextWindow != 12345 {
		t.Fatalf("models = %+v", models)
	}

	// When /v1/models is unavailable, fall back to the built-in catalog.
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer badSrv.Close()
	fallback := New(badSrv.URL, 3*time.Second)
	models, err = fallback.ListModels(context.Background(), iface.Credentials{APIKey: "sk-ant-test"})
	if err != nil {
		t.Fatalf("fallback list models: %v", err)
	}
	found := false
	for _, m := range models {
		if m.ExternalID == probeModel {
			found = true
		}
	}
	if !found {
		t.Errorf("fallback catalog missing %s", probeModel)
	}
}

func TestSanitizeUpstreamText(t *testing.T) {
	got := sanitizeUpstreamText("failed for sk-ant-api03-abcdefghijkl\nsome details")
	if strings.Contains(got, "sk-ant-") {
		t.Errorf("credential leaked: %q", got)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("newline not folded: %q", got)
	}
}
