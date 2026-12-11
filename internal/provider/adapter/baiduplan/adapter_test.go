package baiduplan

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

func TestDefaultBaseURLsAndFactories(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeBaiduPayg); got != types.BaiduPaygBaseURL {
		t.Fatalf("payg default = %q", got)
	}
	if got := types.DefaultBaseURL(types.ProviderTypeBaiduTokenPlan); got != types.BaiduTokenPlanBaseURL {
		t.Fatalf("token plan default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	for _, pt := range []types.ProviderType{types.ProviderTypeBaiduPayg, types.ProviderTypeBaiduTokenPlan} {
		if !registered[pt] {
			t.Errorf("provider type %s not registered", pt)
		}
	}
}

func TestAdapterUsesBaiduBaseURL(t *testing.T) {
	cases := []struct {
		name, cfgURL, wantURL, wantName string
		kind                            types.ProviderType
	}{
		{"payg-default", "", types.BaiduPaygBaseURL, string(types.ProviderTypeBaiduPayg), types.ProviderTypeBaiduPayg},
		{"payg-custom", "https://proxy.example.com/v2/", "https://proxy.example.com/v2", string(types.ProviderTypeBaiduPayg), types.ProviderTypeBaiduPayg},
		{"plan-default", "", types.BaiduTokenPlanBaseURL, string(types.ProviderTypeBaiduTokenPlan), types.ProviderTypeBaiduTokenPlan},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var a *Adapter
			if tc.kind == types.ProviderTypeBaiduPayg {
				a = NewPayg(tc.cfgURL, time.Second)
			} else {
				a = NewTokenPlan(tc.cfgURL, time.Second)
			}
			if a.Name() != tc.wantName || a.BaseURL() != tc.wantURL {
				t.Errorf("name=%q baseURL=%q, want %q / %q", a.Name(), a.BaseURL(), tc.wantName, tc.wantURL)
			}
		})
	}
}

func TestHealthCheckUsesChatEndpoint(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"model not found"}}`))
	}))
	defer srv.Close()

	a := NewTokenPlan(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "token-plan-key"})
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if gotPath != "/chat/completions" || gotAuth != "Bearer token-plan-key" {
		t.Errorf("path=%q auth=%q", gotPath, gotAuth)
	}
	if result.Status != types.HealthHealthy {
		t.Errorf("status = %q, want healthy", result.Status)
	}
}

func TestListModelsUsesBuiltinCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("ListModels must not call upstream, got %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()

	for name, a := range map[string]*Adapter{
		"payg": NewPayg(srv.URL, 3*time.Second),
		"plan": NewTokenPlan(srv.URL, 3*time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			models, err := a.ListModels(context.Background(), iface.Credentials{APIKey: "key"})
			if err != nil {
				t.Fatalf("ListModels: %v", err)
			}
			if len(models) == 0 {
				t.Fatal("empty catalog")
			}
			found := false
			for _, m := range models {
				if m.ExternalID == "deepseek-v3.2" {
					found = true
				}
			}
			if !found {
				t.Error("catalog missing deepseek-v3.2")
			}
		})
	}
}

// TestMutatorDropsUnsupportedThinking protects the enabled-only Qianfan models
// from the generic thinking:disabled control, while models that accept it keep
// the field so empty content on small token budgets is still avoided.
func TestMutatorDropsUnsupportedThinking(t *testing.T) {
	cases := []struct {
		name       string
		model      string
		wantThink  bool
		wantEffort any
	}{
		{"ernie-preview", "ernie-5.5-flash-preview", false, "low"},
		{"glm-flash", "glm-5.3-flash", false, nil},
		{"deepseek", "deepseek-v3.2", true, nil},
		{"ernie-light", "ernie-light-dt-1.0", true, "low"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{
				"model":    tc.model,
				"thinking": map[string]any{"type": "disabled"},
			}
			baiduBodyMutator(body, types.ProviderRequest{Model: tc.model})
			thinking, hasThinking := body["thinking"].(map[string]any)
			if hasThinking != tc.wantThink {
				t.Errorf("thinking present = %v, want %v (%v)", hasThinking, tc.wantThink, body)
			}
			if hasThinking && thinking["type"] == "disabled" && tc.wantThink == false {
				t.Errorf("disabled thinking not dropped: %v", body)
			}
			if got := body["reasoning_effort"]; got != tc.wantEffort {
				t.Errorf("reasoning_effort = %v, want %v", got, tc.wantEffort)
			}
		})
	}
}

func TestMutatorKeepsExplicitReasoningEffort(t *testing.T) {
	body := map[string]any{"model": "ernie-5.5-flash-preview", "reasoning_effort": "high"}
	baiduBodyMutator(body, types.ProviderRequest{Model: "ernie-5.5-flash-preview"})
	if got := body["reasoning_effort"]; got != "high" {
		t.Errorf("reasoning_effort = %v, want high", got)
	}
}

// TestChatRequestThinkingRewrite verifies the mutator is wired into Execute,
// not just directly callable in a unit test.
func TestChatRequestThinkingRewrite(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{}}`))
	}))
	defer srv.Close()

	a := NewPayg(srv.URL, 3*time.Second)
	_, err := a.Execute(context.Background(), types.ProviderRequest{
		Model:     "ernie-5.5-flash-preview",
		Messages:  []types.Message{{Role: "user", Content: "hi"}},
		Reasoning: true,
	}, iface.Credentials{APIKey: "key"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if strings.Contains(gotBody, `"thinking"`) {
		t.Errorf("enabled-only model must not receive thinking field: %s", gotBody)
	}
	if !strings.Contains(gotBody, `"reasoning_effort":"low"`) {
		t.Errorf("missing reasoning_effort low: %s", gotBody)
	}
}
