package aliyunplan

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

var billingTypes = []struct {
	pt      types.ProviderType
	baseURL string
}{
	{types.ProviderTypeAliyunTokenPlan, types.AliyunTokenPlanBaseURL},
	{types.ProviderTypeAliyunCodingPlan, types.AliyunCodingPlanBaseURL},
	{types.ProviderTypeAliyunPayg, types.AliyunPaygBaseURL},
}

func TestDefaultBaseURLAndFactory(t *testing.T) {
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	for _, tc := range billingTypes {
		if got := types.DefaultBaseURL(tc.pt); got != tc.baseURL {
			t.Errorf("%s default base URL = %q, want %q", tc.pt, got, tc.baseURL)
		}
		if got := NewWithType(tc.pt, "", time.Second).BaseURL(); got != tc.baseURL {
			t.Errorf("%s adapter base URL = %q, want %q", tc.pt, got, tc.baseURL)
		}
		if !registered[tc.pt] {
			t.Errorf("%s factory not registered", tc.pt)
		}
	}
	if got := New("", time.Second).BaseURL(); got != types.AliyunTokenPlanBaseURL {
		t.Fatalf("New() base URL = %q, want %q", got, types.AliyunTokenPlanBaseURL)
	}
}

func TestChatRequestUsesBailianThinkingSwitch(t *testing.T) {
	for _, billing := range billingTypes {
		for _, reasoning := range []bool{true, false} {
			t.Run(string(billing.pt)+"/reasoning="+map[bool]string{true: "on", false: "off"}[reasoning], func(t *testing.T) {
				var gotBody map[string]any
				var gotAuth, gotPath string
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					gotPath = r.URL.Path
					gotAuth = r.Header.Get("Authorization")
					buf, _ := io.ReadAll(r.Body)
					if err := json.Unmarshal(buf, &gotBody); err != nil {
						t.Errorf("decode request body: %v", err)
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"model":"qwen3.8-max","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
				}))
				defer srv.Close()

				a := NewWithType(billing.pt, srv.URL, 3*time.Second)
				_, err := a.Execute(context.Background(), types.ProviderRequest{
					Model:     "qwen3.8-max",
					Messages:  []types.Message{{Role: "user", Content: "hi"}},
					Reasoning: reasoning,
				}, iface.Credentials{APIKey: "sk-test-key"})
				if err != nil {
					t.Fatalf("execute: %v", err)
				}
				if gotPath != "/chat/completions" {
					t.Errorf("path = %q, want /chat/completions", gotPath)
				}
				if gotAuth != "Bearer sk-test-key" {
					t.Errorf("auth = %q", gotAuth)
				}
				if _, ok := gotBody["thinking"]; ok {
					t.Errorf("body must not contain generic thinking field: %v", gotBody)
				}
				value, exists := gotBody["enable_thinking"]
				if exists != reasoning {
					t.Fatalf("enable_thinking exists = %v, want %v; body=%v", exists, reasoning, gotBody)
				}
				if exists && value != false {
					t.Errorf("enable_thinking = %v, want false", value)
				}
			})
		}
	}
}

func TestCodingPlanHealthCheckUsesChatProbe(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/models" {
			// Subscription gateway does not expose the models endpoint.
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"model":"qwen3-coder-plus","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	a := NewWithType(types.ProviderTypeAliyunCodingPlan, srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "sk-sp-test"})
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if result.Status != types.HealthHealthy {
		t.Fatalf("status = %s, want healthy (error: %s)", result.Status, result.Error)
	}
	if len(paths) != 1 || paths[0] != "/chat/completions" {
		t.Fatalf("probe paths = %v, want [/chat/completions] only", paths)
	}
}
