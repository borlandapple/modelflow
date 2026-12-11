// Package gateway provides HTTP server implementation.
package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/gateway"
	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// testConfig returns a valid Config for testing.
func testConfig() *config.Config {
	cfg, _ := config.Load()
	return cfg
}

// stubVerifier 是无库单测用的 AuthVerifier：识别固定 dev key，返回带 chat 能力的主体。
// 生产使用真实 auth 模块 Verifier；此处仅为让 gateway 单测脱离数据库运行。
type stubVerifier struct{}

func (stubVerifier) VerifyBearer(_ context.Context, raw string) (*gwid.AuthContext, error) {
	if raw == "mf_dev_key_test" {
		return &gwid.AuthContext{
			PrincipalType: "api_key", TenantID: "00000000-0000-0000-0000-000000000001",
			APIKeyID: "00000000-0000-0000-0000-000000000003", AuthType: "api_key",
			Permissions: []string{"chat:execute"},
		}, nil
	}
	return nil, apperrors.New(apperrors.ErrUnauthorized, "invalid credential", nil)
}

func newTestServer() (*httptest.Server, *config.Config) {
	cfg := testConfig()
	srv := gateway.NewServer(cfg)
	srv.UseAuthVerifier(stubVerifier{})
	return httptest.NewServer(srv.Handler()), cfg
}

func TestHealthEndpoint(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	if result["status"] != "ok" {
		t.Errorf("expected status=ok, got %v", result["status"])
	}
}

func TestPublicConfigEndpoint(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/config/public")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
}

func TestChatCompletion_RequiresAuth(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	// No auth header — should get 401
	body := `{"model":"test","messages":[{"role":"user","content":"hi"}]}`
	resp, err := http.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401 without auth, got %d", resp.StatusCode)
	}
}

func TestChatCompletion_Success(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	body := `{"model":"ollama/qwen3.5:9b","messages":[{"role":"user","content":"Hello!"}]}`
	req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer mf_dev_key_test")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, string(body))
	}

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)

	// Verify OpenAI-compatible response structure
	if result["object"] != "chat.completion" {
		t.Errorf("expected object=chat.completion, got %v", result["object"])
	}
	choices, ok := result["choices"].([]any)
	if !ok || len(choices) == 0 {
		t.Fatal("expected at least one choice")
	}
}

func TestChatCompletion_Validation(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	tests := []struct {
		name string
		body string
		want int
	}{
		{"missing model", `{"messages":[{"role":"user","content":"hi"}]}`, 400},
		{"missing messages", `{"model":"test"}`, 400},
		{"empty messages", `{"model":"test","messages":[]}`, 400},
		{"invalid role", `{"model":"test","messages":[{"role":"invalid","content":"hi"}]}`, 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer mf_dev_key_test")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.want {
				t.Errorf("expected %d, got %d", tt.want, resp.StatusCode)
			}
		})
	}
}

func TestChatCompletion_Streaming(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	body := `{"model":"ollama/qwen3.5:9b","messages":[{"role":"user","content":"Stream me!"}],"stream":true}`
	req, _ := http.NewRequest("POST", ts.URL+"/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer mf_dev_key_test")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req = req.WithContext(ctx)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// Verify SSE content type
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/event-stream") {
		t.Errorf("expected text/event-stream, got %s", ct)
	}

	// Read all SSE data — should contain [DONE] at the end
	var buf bytes.Buffer
	io.Copy(&buf, resp.Body)
	output := buf.String()

	if !strings.Contains(output, "data: [DONE]") {
		t.Error("expected SSE stream to end with [DONE]")
	}
	if !strings.Contains(output, `"object":"chat.completion.chunk"`) {
		t.Error("expected stream chunks with chat.completion.chunk object")
	}
}

func TestListModels(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	req, _ := http.NewRequest("GET", ts.URL+"/v1/models", nil)
	req.Header.Set("Authorization", "Bearer mf_dev_key_test")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)

	data, ok := result["data"].([]any)
	if !ok || len(data) == 0 {
		t.Error("expected models data")
	}
}

func TestGetModel(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	req, _ := http.NewRequest("GET", ts.URL+"/v1/models/qwen2.5", nil)
	req.Header.Set("Authorization", "Bearer mf_dev_key_test")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	// Our demo models have IDs like "ollama/qwen3.5:9b" which contain /
	// and Go 1.22 {id} matcher doesn't cross / boundaries, so this correctly 404s.
	// The {id...} triple-dot matcher would work but is reserved for future.
	// For P01, the handler correctly returns 404 for a non-existent model here.
	if resp.StatusCode != http.StatusNotFound {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 404 for non-existent test ID, got %d: %s", resp.StatusCode, string(body))
	}
}

func TestGetModel_NotFound(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	req, _ := http.NewRequest("GET", ts.URL+"/v1/models/nonexistent", nil)
	req.Header.Set("Authorization", "Bearer mf_dev_key_test")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestRequestIDPropagation(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	rid := resp.Header.Get("X-Request-ID")
	if rid == "" {
		t.Error("expected X-Request-ID header in response")
	}
}

func TestCORSHeaders(t *testing.T) {
	ts, _ := newTestServer()
	defer ts.Close()

	req, _ := http.NewRequest("OPTIONS", ts.URL+"/v1/chat/completions", nil)
	req.Header.Set("Origin", "https://example.com")
	req.Header.Set("Access-Control-Request-Method", "POST")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	aco := resp.Header.Get("Access-Control-Allow-Origin")
	if aco != "*" {
		t.Errorf("expected CORS allow origin *, got %s", aco)
	}
}

// --- P0-5：/v1/models 读取真实 Model Registry（通过 ModelQuerier 端口）---

type fakeModelQuerier struct {
	models    []gwid.ModelInfo
	err       error
	gotTenant string
	gotID     string
}

func (f *fakeModelQuerier) ListModels(_ context.Context, tenantID string) ([]gwid.ModelInfo, error) {
	f.gotTenant = tenantID
	return f.models, f.err
}

func (f *fakeModelQuerier) GetModel(_ context.Context, tenantID, modelID string) (*gwid.ModelInfo, error) {
	f.gotTenant = tenantID
	f.gotID = modelID
	if f.err != nil {
		return nil, f.err
	}
	for i := range f.models {
		if f.models[i].ID == modelID || f.models[i].RegistryID == modelID {
			return &f.models[i], nil
		}
	}
	return nil, nil
}

func newTestServerWithModels(c gwid.ModelQuerier) *httptest.Server {
	srv := gateway.NewServer(testConfig())
	srv.UseAuthVerifier(stubVerifier{})
	srv.UseModels(c)
	return httptest.NewServer(srv.Handler())
}

func modelsRequest(t *testing.T, url string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer mf_dev_key_test")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestListModelsUsesRegistry(t *testing.T) {
	fake := &fakeModelQuerier{models: []gwid.ModelInfo{{
		ID: "qwen3.5:9b", ExternalID: "qwen3.5:9b",
		RegistryID: "6f4dc096-7d1d-4d59-b1c5-8b4e339e27ba", ProviderName: "Ollama Local",
		DisplayName: "qwen3.5:9b", ContextWindow: 262144, Capabilities: []string{"chat"}, Enabled: true,
	}}}
	ts := newTestServerWithModels(fake)
	defer ts.Close()

	resp := modelsRequest(t, ts.URL+"/v1/models")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}

	var result struct {
		Object string `json:"object"`
		Data   []struct {
			ID       string `json:"id"`
			ModelID  string `json:"modelflow_model_id"`
			Provider string `json:"modelflow_provider"`
			Created  int64  `json:"created"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Object != "list" || len(result.Data) != 1 {
		t.Fatalf("unexpected payload: %+v", result)
	}
	got := result.Data[0]
	if got.ID != "qwen3.5:9b" || got.ModelID != fake.models[0].RegistryID || got.Provider != "Ollama Local" {
		t.Errorf("unexpected model object: %+v", got)
	}
	if got.Created <= 0 {
		t.Errorf("expected positive created timestamp, got %d", got.Created)
	}
	if want := "00000000-0000-0000-0000-000000000001"; fake.gotTenant != want {
		t.Errorf("tenant not propagated: got %q, want %q", fake.gotTenant, want)
	}
}

func TestListModelsEmptyAndRegistryError(t *testing.T) {
	empty := newTestServerWithModels(&fakeModelQuerier{})
	defer empty.Close()
	resp := modelsRequest(t, empty.URL+"/v1/models")
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"data":[]`) {
		t.Fatalf("expected empty array, got %d: %s", resp.StatusCode, body)
	}

	failing := newTestServerWithModels(&fakeModelQuerier{err: errors.New("registry down")})
	defer failing.Close()
	resp2 := modelsRequest(t, failing.URL+"/v1/models")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on registry failure, got %d", resp2.StatusCode)
	}
}

func TestGetModelUsesRegistry(t *testing.T) {
	fake := &fakeModelQuerier{models: []gwid.ModelInfo{{
		ID: "qwen3.5:9b", RegistryID: "6f4dc096-7d1d-4d59-b1c5-8b4e339e27ba",
		Enabled: true,
	}}}
	ts := newTestServerWithModels(fake)
	defer ts.Close()

	resp := modelsRequest(t, ts.URL+"/v1/models/"+fake.models[0].ID)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var got openAIModelResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "qwen3.5:9b" || fake.gotID != "qwen3.5:9b" {
		t.Errorf("unexpected get-model result: %+v, queried id=%q", got, fake.gotID)
	}

	missing := modelsRequest(t, ts.URL+"/v1/models/nonexistent")
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for unknown model, got %d", missing.StatusCode)
	}
}

type openAIModelResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
}

// P0-5 验收补测：文档宣称但此前无覆盖的分支。

// TestListModelsRequiresAuth：/v1/models 数据面无认证必须 401，
// 不能退化为演示数据或跨租户列表。
func TestListModelsRequiresAuth(t *testing.T) {
	ts := newTestServerWithModels(&fakeModelQuerier{})
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated /v1/models should be 401, got %d", resp.StatusCode)
	}
}

// TestGetModelSlashInID：模型名含 /（如 huggingface 风格 org/model）时，
// 路由必须用 {id...} 捕获完整路径，不能截断。
func TestGetModelSlashInID(t *testing.T) {
	fake := &fakeModelQuerier{models: []gwid.ModelInfo{{
		ID: "org/qwen-7b", RegistryID: "6f4dc096-7d1d-4d59-b1c5-8b4e339e27ba", Enabled: true,
	}}}
	ts := newTestServerWithModels(fake)
	defer ts.Close()

	resp := modelsRequest(t, ts.URL+"/v1/models/org/qwen-7b")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("model id with slash should resolve, got %d: %s", resp.StatusCode, body)
	}
	if fake.gotID != "org/qwen-7b" {
		t.Errorf("queried id = %q, want full 'org/qwen-7b'", fake.gotID)
	}
}

// TestGetModelRegistryError：GetModel 路径上注册表故障必须返回 OpenAI 兼容 503，
// 此前只有 ListModels 的 503 被测。
func TestGetModelRegistryError(t *testing.T) {
	ts := newTestServerWithModels(&fakeModelQuerier{err: errors.New("registry down")})
	defer ts.Close()

	resp := modelsRequest(t, ts.URL+"/v1/models/qwen3.5:9b")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("registry failure on GetModel should be 503, got %d", resp.StatusCode)
	}
}
