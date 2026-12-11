package glmplan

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
	if got := types.DefaultBaseURL(types.ProviderTypeGlmPayg); got != types.GlmPaygBaseURL {
		t.Fatalf("glm_payg default = %q, want %q", got, types.GlmPaygBaseURL)
	}
	if got := types.DefaultBaseURL(types.ProviderTypeGlmCodingPlan); got != types.GlmCodingPlanBaseURL {
		t.Fatalf("glm_coding_plan default = %q, want %q", got, types.GlmCodingPlanBaseURL)
	}
	// The two quotas must not share an endpoint.
	if types.GlmPaygBaseURL == types.GlmCodingPlanBaseURL {
		t.Fatal("payg and coding plan must use different endpoints")
	}
}

func TestFactoriesRegistered(t *testing.T) {
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	for _, pt := range []types.ProviderType{types.ProviderTypeGlmPayg, types.ProviderTypeGlmCodingPlan} {
		if !registered[pt] {
			t.Errorf("provider type %s not registered", pt)
		}
	}
}

func TestAdapterUsesGLMBaseURL(t *testing.T) {
	cases := []struct {
		name     string
		kind     types.ProviderType
		cfgURL   string
		wantURL  string
		wantName string
	}{
		{"payg-default", types.ProviderTypeGlmPayg, "", types.GlmPaygBaseURL, string(types.ProviderTypeGlmPayg)},
		{"payg-custom", types.ProviderTypeGlmPayg, "https://proxy.example.com/v4/", "https://proxy.example.com/v4", string(types.ProviderTypeGlmPayg)},
		{"coding-default", types.ProviderTypeGlmCodingPlan, "", types.GlmCodingPlanBaseURL, string(types.ProviderTypeGlmCodingPlan)},
		{"coding-custom", types.ProviderTypeGlmCodingPlan, "https://proxy.example.com/coding/v4", "https://proxy.example.com/coding/v4", string(types.ProviderTypeGlmCodingPlan)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var a *Adapter
			if tc.kind == types.ProviderTypeGlmPayg {
				a = NewPayg(tc.cfgURL, time.Second)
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

// TestHealthCheckUsesChatEndpoint verifies the health probe goes to
// /chat/completions (GLM plan gateways may not implement GET /models) and
// carries the API key, while a 4xx model-not-found still counts as healthy.
func TestHealthCheckUsesChatEndpoint(t *testing.T) {
	var gotPath, gotMethod, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod, gotAuth = r.URL.Path, r.Method, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"ModelNotFound","message":"model not found"}}`))
	}))
	defer srv.Close()

	a := NewCodingPlan(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "glm-plan-key"})
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if gotPath != "/chat/completions" || gotMethod != "POST" {
		t.Errorf("probe = %s %s, want POST /chat/completions", gotMethod, gotPath)
	}
	if gotAuth != "Bearer glm-plan-key" {
		t.Errorf("probe auth = %q", gotAuth)
	}
	if result.Status != types.HealthHealthy {
		t.Errorf("health status = %q, want healthy", result.Status)
	}
}

func TestHealthCheckStillFlagsReal401(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"AuthenticationError","message":"invalid api key"}}`))
	}))
	defer srv.Close()

	a := NewPayg(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "bad-key"})
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if result.Status != types.HealthDegraded {
		t.Errorf("health status = %q, want degraded", result.Status)
	}
}

// TestListModelsUsesBuiltinCatalog verifies model sync does not hit upstream.
func TestListModelsUsesBuiltinCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("ListModels must not call upstream, got %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	for name, a := range map[string]*Adapter{
		"payg":   NewPayg(srv.URL, 3*time.Second),
		"coding": NewCodingPlan(srv.URL, 3*time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			models, err := a.ListModels(context.Background(), iface.Credentials{APIKey: "key"})
			if err != nil {
				t.Fatalf("ListModels: %v", err)
			}
			if len(models) == 0 {
				t.Fatal("empty catalog")
			}
			want := map[string]bool{}
			if name == "coding" {
				want["glm-5.4"] = false
			} else {
				want["glm-4.6"] = false
				// GLM-5.4 standard API is not generally open yet.
				for _, m := range models {
					if m.ExternalID == "glm-5.4" {
						t.Error("payg catalog must not include glm-5.4")
					}
				}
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

// TestChatRequestDisablesThinkingOnReasoningModels checks GLM's standard
// thinking.type control is emitted for reasoning models, matching the
// Coding Plan docs (thinking.type = disabled turns off the thinking phase).
func TestChatRequestDisablesThinkingOnReasoningModels(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"model":"glm-5.4","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	a := NewCodingPlan(srv.URL, 3*time.Second)
	_, err := a.Execute(context.Background(), types.ProviderRequest{
		Model:     "glm-5.4",
		Messages:  []types.Message{{Role: "user", Content: "hi"}},
		Reasoning: true,
	}, iface.Credentials{APIKey: "glm-plan-key"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(gotBody, `"type":"disabled"`) {
		t.Errorf("reasoning request must disable thinking, body: %s", gotBody)
	}
}
