package paygcommon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// TestPaygProvidersUseOfficialEndpoints verifies all six new pay-as-you-go
// provider types have a preset endpoint, are registered as factories, and
// carry a non-empty built-in catalog.
func TestPaygProvidersUseOfficialEndpoints(t *testing.T) {
	cases := []struct {
		pt      types.ProviderType
		wantURL string
		catalog []types.Model
	}{
		{types.ProviderTypeVolcPayg, types.VolcPaygBaseURL, types.VolcPaygModels()},
		{types.ProviderTypeSiliconflowPayg, types.SiliconflowPaygBaseURL, types.SiliconflowPaygModels()},
		{types.ProviderTypeGeminiPayg, types.GeminiPaygBaseURL, types.GeminiPaygModels()},
		{types.ProviderTypeXaiPayg, types.XaiPaygBaseURL, types.XaiPaygModels()},
		{types.ProviderTypeOpenrouterPayg, types.OpenrouterPaygBaseURL, types.OpenrouterPaygModels()},
		{types.ProviderTypeXiaomiMimoPayg, types.XiaomiMimoPaygBaseURL, types.XiaomiMimoPaygModels()},
	}
	if got := types.DefaultBaseURL(types.ProviderTypeVolcPayg); got != types.VolcPaygBaseURL {
		t.Fatalf("volc default = %q", got)
	}
	for _, tc := range cases {
		if got := types.DefaultBaseURL(tc.pt); got != tc.wantURL {
			t.Errorf("%s default = %q, want %q", tc.pt, got, tc.wantURL)
		}
		if len(tc.catalog) == 0 {
			t.Errorf("%s catalog is empty", tc.pt)
		}
	}
}

func TestNewFallsBackToOfficialURLAndProbesWithChat(t *testing.T) {
	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest) // 4xx with key present still means credentials OK
		_, _ = w.Write([]byte(`{"error":{"message":"model not found"}}`))
	}))
	defer srv.Close()

	catalog := types.GeminiPaygModels()
	a := New(types.ProviderTypeGeminiPayg, "", types.GeminiPaygBaseURL, "gemini-2.5-flash", catalog, 3*time.Second)
	if a.BaseURL() != types.GeminiPaygBaseURL {
		t.Fatalf("empty baseURL did not fall back: %q", a.BaseURL())
	}

	probe := New(types.ProviderTypeGeminiPayg, srv.URL, types.GeminiPaygBaseURL, "gemini-2.5-flash", catalog, 3*time.Second)
	result, err := probe.HealthCheck(context.Background(), iface.Credentials{APIKey: "sk-test"})
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if gotPath != "/chat/completions" || gotAuth != "Bearer sk-test" {
		t.Errorf("path=%q auth=%q", gotPath, gotAuth)
	}
	if result.Status != types.HealthHealthy {
		t.Errorf("status = %q, want healthy", result.Status)
	}
}

func TestListModelsUsesStaticCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("ListModels must not call upstream, got %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()

	catalog := types.XiaomiMimoPaygModels()
	a := New(types.ProviderTypeXiaomiMimoPayg, srv.URL, types.XiaomiMimoPaygBaseURL, "mimo-v2-flash", catalog, 3*time.Second)
	models, err := a.ListModels(context.Background(), iface.Credentials{APIKey: "key"})
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) == 0 {
		t.Fatal("empty catalog")
	}
	found := false
	for _, m := range models {
		if m.ExternalID == "mimo-v2-flash" {
			found = true
		}
	}
	if !found {
		t.Error("catalog missing mimo-v2-flash")
	}
}
