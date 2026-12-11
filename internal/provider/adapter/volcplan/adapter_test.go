package volcplan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestDefaultBaseURLs(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeVolcAgentPlan); got != types.VolcAgentPlanBaseURL {
		t.Fatalf("agent plan default = %q, want %q", got, types.VolcAgentPlanBaseURL)
	}
	if got := types.DefaultBaseURL(types.ProviderTypeVolcCodingPlan); got != types.VolcCodingPlanBaseURL {
		t.Fatalf("coding plan default = %q, want %q", got, types.VolcCodingPlanBaseURL)
	}
	if got := types.DefaultBaseURL(types.ProviderTypeOpenAICompatible); got != "" {
		t.Fatalf("openai_compatible should have no preset, got %q", got)
	}
}

func TestFactoriesRegistered(t *testing.T) {
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	for _, pt := range []types.ProviderType{types.ProviderTypeVolcAgentPlan, types.ProviderTypeVolcCodingPlan} {
		if !registered[pt] {
			t.Errorf("provider type %s not registered", pt)
		}
	}
}

func TestAdapterUsesPlanBaseURL(t *testing.T) {
	cases := []struct {
		name     string
		kind     types.ProviderType
		cfgURL   string
		wantURL  string
		wantName string
	}{
		{"agent-default", types.ProviderTypeVolcAgentPlan, "", types.VolcAgentPlanBaseURL, agentPlanName},
		{"agent-custom", types.ProviderTypeVolcAgentPlan, "https://proxy.example.com/v3/", "https://proxy.example.com/v3", agentPlanName},
		{"coding-default", types.ProviderTypeVolcCodingPlan, "", types.VolcCodingPlanBaseURL, codingPlanName},
		{"coding-custom", types.ProviderTypeVolcCodingPlan, "https://proxy.example.com/coding/v3", "https://proxy.example.com/coding/v3", codingPlanName},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 直接调用构造函数，工厂注册由 TestFactoriesRegistered 覆盖。
			var a *Adapter
			if tc.kind == types.ProviderTypeVolcAgentPlan {
				a = NewAgentPlan(tc.cfgURL, time.Second)
			} else {
				a = NewCodingPlan(tc.cfgURL, time.Second)
			}
			if a.Name() != tc.wantName {
				t.Errorf("name = %q, want %q", a.Name(), tc.wantName)
			}
			if a.BaseURL() != tc.wantURL {
				t.Errorf("baseURL = %q, want %q", a.BaseURL(), tc.wantURL)
			}
		})
	}
}

// TestChatRequestUsesPlanEndpoint 验证请求确实发到 Plan 的 /chat/completions，
// 且 Authorization 使用传入的 API Key（套餐专属 Key 由调用方注入）。
// TestHealthCheckUsesChatEndpoint is a regression test for the Ark Plan /models
// 401 false alarm: Agent/Coding Plan does not implement GET /models, so the
// health probe must hit /chat/completions instead.
func TestHealthCheckUsesChatEndpoint(t *testing.T) {
	var gotPath, gotMethod, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod, gotAuth = r.URL.Path, r.Method, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		// Emulate an auth success + model-not-found on the probe: credentials
		// are valid, so health should be healthy (4xx in chat-probe mode).
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"ModelNotFound","message":"model not found"}}`))
	}))
	defer srv.Close()

	a := NewAgentPlan(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "plan-secret-key"})
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("probe path = %q, want /chat/completions", gotPath)
	}
	if gotMethod != "POST" {
		t.Errorf("probe method = %q, want POST", gotMethod)
	}
	if gotAuth != "Bearer plan-secret-key" {
		t.Errorf("probe auth = %q", gotAuth)
	}
	if result.Status != types.HealthHealthy {
		t.Errorf("health status = %q, want healthy (valid credentials)", result.Status)
	}
}

// TestHealthCheckStillFlagsReal401 makes sure a genuine credential failure on
// the chat probe is still reported as degraded.
func TestHealthCheckStillFlagsReal401(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"AuthenticationError","message":"Required authenticated query context is missing"}}`))
	}))
	defer srv.Close()

	a := NewCodingPlan(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "bad-key"})
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if result.Status != types.HealthDegraded {
		t.Errorf("health status = %q, want degraded", result.Status)
	}
	if !strings.Contains(result.Error, "auth failed") {
		t.Errorf("health error = %q, want auth failed", result.Error)
	}
}

// TestListModelsUsesBuiltinCatalog verifies the Ark plan sync path: the gateway
// has no GET /models, so ListModels must return the documented model catalog
// without making any HTTP request.
func TestListModelsUsesBuiltinCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("ListModels must not call upstream, got %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	for name, a := range map[string]*Adapter{
		"agent":  NewAgentPlan(srv.URL, 3*time.Second),
		"coding": NewCodingPlan(srv.URL, 3*time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			models, err := a.ListModels(context.Background(), iface.Credentials{APIKey: "plan-key"})
			if err != nil {
				t.Fatalf("ListModels: %v", err)
			}
			if len(models) < 10 {
				t.Fatalf("got %d models, want the documented catalog (>=10)", len(models))
			}
			want := map[string]bool{
				"ark-code-latest":             false,
				"deepseek-v4.1-flash-economy": false,
				"glm-5.4":                     false,
				"kimi-k3.1-pro":               false,
			}
			for _, m := range models {
				if _, ok := want[m.ExternalID]; ok {
					want[m.ExternalID] = true
				}
				if m.DisplayName == "" || m.ContextWindow <= 0 {
					t.Errorf("model %q has empty display name or invalid context window", m.ExternalID)
				}
			}
			for id, found := range want {
				if !found {
					t.Errorf("catalog missing %q", id)
				}
			}
		})
	}
}

func TestChatRequestUsesPlanEndpoint(t *testing.T) {
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"model":"ark-code-latest","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	a := NewCodingPlan(srv.URL, 3*time.Second)
	_, err := a.Execute(context.Background(), types.ProviderRequest{
		Model:    "ark-code-latest",
		Messages: []types.Message{{Role: "user", Content: "hi"}},
	}, iface.Credentials{APIKey: "plan-secret-key"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer plan-secret-key" {
		t.Errorf("auth = %q", gotAuth)
	}
	if !strings.Contains(gotBody, "ark-code-latest") {
		t.Errorf("body missing model: %s", gotBody)
	}
}
