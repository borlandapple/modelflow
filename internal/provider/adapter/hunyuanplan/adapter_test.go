package hunyuanplan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestDefaultBaseURLsAndFactories(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeHunyuanPayg); got != types.HunyuanPaygBaseURL {
		t.Fatalf("payg default = %q", got)
	}
	if got := types.DefaultBaseURL(types.ProviderTypeHunyuanTokenPlan); got != types.HunyuanTokenPlanBaseURL {
		t.Fatalf("token plan default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	for _, pt := range []types.ProviderType{types.ProviderTypeHunyuanPayg, types.ProviderTypeHunyuanTokenPlan} {
		if !registered[pt] {
			t.Errorf("provider type %s not registered", pt)
		}
	}
}

func TestAdapterUsesHunyuanBaseURL(t *testing.T) {
	cases := []struct {
		name, cfgURL, wantURL, wantName string
		kind                            types.ProviderType
	}{
		{"payg-default", "", types.HunyuanPaygBaseURL, string(types.ProviderTypeHunyuanPayg), types.ProviderTypeHunyuanPayg},
		{"plan-default", "", types.HunyuanTokenPlanBaseURL, string(types.ProviderTypeHunyuanTokenPlan), types.ProviderTypeHunyuanTokenPlan},
		{"plan-custom", "https://proxy.example.com/plan/v3/", "https://proxy.example.com/plan/v3", string(types.ProviderTypeHunyuanTokenPlan), types.ProviderTypeHunyuanTokenPlan},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var a *Adapter
			if tc.kind == types.ProviderTypeHunyuanPayg {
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
	result, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "sk-tp-key"})
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if gotPath != "/chat/completions" || gotAuth != "Bearer sk-tp-key" {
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
				if m.ExternalID == "hy4-flash" {
					found = true
				}
			}
			if !found {
				t.Error("catalog missing hy4-flash")
			}
		})
	}
}
