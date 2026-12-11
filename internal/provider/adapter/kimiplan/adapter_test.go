package kimiplan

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
	if got := types.DefaultBaseURL(types.ProviderTypeKimiPayg); got != types.KimiPaygBaseURL {
		t.Fatalf("payg default = %q", got)
	}
	if got := types.DefaultBaseURL(types.ProviderTypeKimiCodingPlan); got != types.KimiCodingPlanBaseURL {
		t.Fatalf("coding default = %q", got)
	}
	if types.KimiPaygBaseURL == types.KimiCodingPlanBaseURL {
		t.Fatal("payg and coding plan must use different endpoints")
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	for _, pt := range []types.ProviderType{types.ProviderTypeKimiPayg, types.ProviderTypeKimiCodingPlan} {
		if !registered[pt] {
			t.Errorf("provider type %s not registered", pt)
		}
	}
}

func TestAdapterUsesKimiBaseURL(t *testing.T) {
	cases := []struct {
		name, cfgURL, wantURL, wantName string
		kind                            types.ProviderType
	}{
		{"payg-default", "", types.KimiPaygBaseURL, string(types.ProviderTypeKimiPayg), types.ProviderTypeKimiPayg},
		{"payg-custom", "https://proxy.example.com/v1/", "https://proxy.example.com/v1", string(types.ProviderTypeKimiPayg), types.ProviderTypeKimiPayg},
		{"coding-default", "", types.KimiCodingPlanBaseURL, string(types.ProviderTypeKimiCodingPlan), types.ProviderTypeKimiCodingPlan},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var a *Adapter
			if tc.kind == types.ProviderTypeKimiPayg {
				a = NewPayg(tc.cfgURL, time.Second)
			} else {
				a = NewCodingPlan(tc.cfgURL, time.Second)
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

	a := NewPayg(srv.URL, 3*time.Second)
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "kimi-key"})
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if gotPath != "/chat/completions" || gotAuth != "Bearer kimi-key" {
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
			want := "kimi-k3.1-pro"
			if name == "coding" {
				want = "k3.1-pro"
			}
			found := false
			for _, m := range models {
				if m.ExternalID == want {
					found = true
				}
			}
			if !found {
				t.Errorf("catalog missing %q", want)
			}
		})
	}
}

// TestChatRequestStripsFixedParams verifies K3-series fixed parameters and the
// unsupported thinking field are not sent upstream.
func TestChatRequestStripsFixedParams(t *testing.T) {
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"model":"kimi-k3.1-pro","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer srv.Close()

	a := NewPayg(srv.URL, 3*time.Second)
	temp := 0.5
	topP := 0.8
	_, err := a.Execute(context.Background(), types.ProviderRequest{
		Model:       "kimi-k3.1-pro",
		Messages:    []types.Message{{Role: "user", Content: "hi"}},
		Temperature: &temp,
		TopP:        &topP,
		Reasoning:   true,
	}, iface.Credentials{APIKey: "kimi-key"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	for _, field := range []string{`"temperature"`, `"top_p"`, `"thinking"`, `"n"`} {
		if strings.Contains(gotBody, field) {
			t.Errorf("body must not contain %s: %s", field, gotBody)
		}
	}
}
