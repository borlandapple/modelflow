package minimaxplan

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
	if got := types.DefaultBaseURL(types.ProviderTypeMinimaxPayg); got != types.MinimaxPaygBaseURL {
		t.Fatalf("payg default = %q", got)
	}
	if got := types.DefaultBaseURL(types.ProviderTypeMinimaxMPlan); got != types.MinimaxMPlanBaseURL {
		t.Fatalf("m plan default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	for _, pt := range []types.ProviderType{types.ProviderTypeMinimaxPayg, types.ProviderTypeMinimaxMPlan} {
		if !registered[pt] {
			t.Errorf("provider type %s not registered", pt)
		}
	}
}

func TestAdapterUsesMinimaxBaseURL(t *testing.T) {
	cases := []struct {
		name, cfgURL, wantURL, wantName string
		kind                            types.ProviderType
	}{
		{"payg-default", "", types.MinimaxPaygBaseURL, string(types.ProviderTypeMinimaxPayg), types.ProviderTypeMinimaxPayg},
		{"payg-custom", "https://proxy.example.com/v1/", "https://proxy.example.com/v1", string(types.ProviderTypeMinimaxPayg), types.ProviderTypeMinimaxPayg},
		{"mplan-default", "", types.MinimaxMPlanBaseURL, string(types.ProviderTypeMinimaxMPlan), types.ProviderTypeMinimaxMPlan},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var a *Adapter
			if tc.kind == types.ProviderTypeMinimaxPayg {
				a = NewPayg(tc.cfgURL, time.Second)
			} else {
				a = NewMPlan(tc.cfgURL, time.Second)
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

	a := NewMPlan(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "sk-cp-key"})
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if gotPath != "/chat/completions" || gotAuth != "Bearer sk-cp-key" {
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
		"payg":  NewPayg(srv.URL, 3*time.Second),
		"mplan": NewMPlan(srv.URL, 3*time.Second),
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
				if m.ExternalID == "MiniMax-M3.1-Flash" {
					found = true
				}
			}
			if !found {
				t.Error("catalog missing MiniMax-M3.1-Flash")
			}
		})
	}
}

// TestChatRequestThinkingByModel verifies the forced-thinking rewrite applies
// only to M3.1-Flash. M3 accepts thinking:disabled to skip the think phase, so
// rewriting it to adaptive there would reintroduce empty content on small budgets.
func TestChatRequestThinkingByModel(t *testing.T) {
	cases := []struct {
		name       string
		model      string
		wantAdaptive bool
	}{
		{"flash-forced", "MiniMax-M3.1-Flash", true},
		{"m3-can-disable", "MiniMax-M3", false},
		{"m2-can-disable", "MiniMax-M2.7", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				buf := make([]byte, 8192)
				n, _ := r.Body.Read(buf)
				gotBody = string(buf[:n])
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{}}`))
			}))
			defer srv.Close()

			maxTokens := 100
			a := NewPayg(srv.URL, 3*time.Second)
			_, err := a.Execute(context.Background(), types.ProviderRequest{
				Model:     tc.model,
				Messages:  []types.Message{{Role: "user", Content: "hi"}},
				MaxTokens: &maxTokens,
				Reasoning: true, // triggers generic thinking:disabled
			}, iface.Credentials{APIKey: "sk-api-key"})
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if strings.Contains(gotBody, `"max_tokens"`) {
				t.Errorf("max_tokens should be renamed: %s", gotBody)
			}
			if !strings.Contains(gotBody, `"max_completion_tokens":100`) {
				t.Errorf("missing max_completion_tokens: %s", gotBody)
			}
			if tc.wantAdaptive {
				if strings.Contains(gotBody, `disabled`) || !strings.Contains(gotBody, `"type":"adaptive"`) {
					t.Errorf("flash must rewrite disabled->adaptive: %s", gotBody)
				}
			} else {
				if !strings.Contains(gotBody, `"type":"disabled"`) {
					t.Errorf("non-forced model must keep disabled: %s", gotBody)
				}
			}
		})
	}
}

// TestMutatorReasoningEffortNoneGuard protects M3.1-Flash against an invalid
// "none" effort (it forces thinking and would return 400).
func TestMutatorReasoningEffortNoneGuard(t *testing.T) {
	body := map[string]any{
		"model":            "MiniMax-M3.1-Flash",
		"reasoning_effort": "none",
		"max_tokens":       10,
	}
	minimaxBodyMutator(body, types.ProviderRequest{Model: "MiniMax-M3.1-Flash"})
	if got := body["reasoning_effort"]; got != "low" {
		t.Errorf("reasoning_effort = %v, want low", got)
	}
	if _, ok := body["max_tokens"]; ok {
		t.Error("max_tokens should be renamed")
	}
	if body["max_completion_tokens"] != 10 {
		t.Errorf("max_completion_tokens = %v, want 10", body["max_completion_tokens"])
	}

	// Non-forced model: "none" is left intact (M3 can disable thinking).
	body2 := map[string]any{"model": "MiniMax-M3", "reasoning_effort": "none"}
	minimaxBodyMutator(body2, types.ProviderRequest{Model: "MiniMax-M3"})
	if got := body2["reasoning_effort"]; got != "none" {
		t.Errorf("non-forced reasoning_effort = %v, want none", got)
	}
}

// TestHealthCheckProbeBodyUsesMutator verifies the probe request also goes
// through the mutator: MiniMax's deprecated max_tokens must be renamed there too.
func TestHealthCheckProbeBodyUsesMutator(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid key"}}`))
	}))
	defer srv.Close()

	a := NewPayg(srv.URL, 3*time.Second)
	if _, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "sk-api-key"}); err != nil {
		t.Fatalf("health: %v", err)
	}
	if strings.Contains(gotBody, `"max_tokens"`) {
		t.Errorf("probe max_tokens should be renamed: %s", gotBody)
	}
	if !strings.Contains(gotBody, `"max_completion_tokens":1`) {
		t.Errorf("probe missing max_completion_tokens:1: %s", gotBody)
	}
}
