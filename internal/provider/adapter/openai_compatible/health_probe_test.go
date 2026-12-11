package openai_compatible

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// TestArkPlanURLFallsBackToChatProbe verifies that a generic openai_compatible
// provider pointed at an Ark Agent/Coding Plan endpoint does not probe GET
// /models (which those gateways do not implement and return a misleading 401).
func TestArkPlanURLFallsBackToChatProbe(t *testing.T) {
	cases := []struct {
		name      string
		urlSuffix string
	}{
		{"agent-plan", "/api/plan/v3"},
		{"coding-plan", "/api/coding/v3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tc.urlSuffix+"/models" {
					t.Errorf("must not probe /models on an Ark plan endpoint")
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				if r.URL.Path == tc.urlSuffix+"/chat/completions" && r.Method == "POST" {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":1,"model":"ark-code-latest","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
					return
				}
				w.WriteHeader(http.StatusNotFound)
			}))
			defer srv.Close()

			a := New(srv.URL+tc.urlSuffix, 3*time.Second)
			res, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "plan-key"})
			if err != nil {
				t.Fatalf("health check: %v", err)
			}
			if res.Status != types.HealthHealthy {
				t.Errorf("health status = %q, want healthy", res.Status)
			}
		})
	}
}

// TestArkPlanURLFallsBackToStaticCatalog verifies that a generic
// openai_compatible provider pointed at an Ark plan endpoint syncs the built-in
// model catalog instead of GET /models (which those gateways do not implement).
// This covers providers the user already created and cannot change the type of.
func TestArkPlanURLFallsBackToStaticCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/plan/v3/models" {
			t.Errorf("must not list /models on an Ark plan endpoint")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	a := New(srv.URL+"/api/plan/v3", 3*time.Second)
	models, err := a.ListModels(context.Background(), iface.Credentials{APIKey: "plan-key"})
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) < 10 {
		t.Fatalf("got %d models, want built-in catalog (>=10)", len(models))
	}
}

// TestGenericStillUsesModelsProbe ensures the default behaviour is unchanged
// for ordinary OpenAI-compatible services.
func TestGenericStillUsesModelsProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	a := New(srv.URL, 3*time.Second)
	res, err := a.HealthCheck(context.Background(), iface.Credentials{APIKey: "k"})
	if err != nil {
		t.Fatalf("health check: %v", err)
	}
	if res.Status != types.HealthHealthy {
		t.Errorf("health status = %q, want healthy", res.Status)
	}
	if a.healthProbe.useChat {
		t.Errorf("generic adapter should use /models probe")
	}
}
