package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/provider/handler"
	"github.com/modelflow/modelflow/internal/provider/repository"
)

// TestModelCapabilitiesEndpoint 验证真实库上的能力解析 API 与租户隔离。
func TestModelCapabilitiesEndpoint(t *testing.T) {
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 4, MaxIdle: 1,
	})
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	repo := repository.NewModelRegistryRepo(db)
	const mainTenant = "00000000-0000-0000-0000-000000000001"
	models, err := repo.List(context.Background(), repository.ModelFilter{
		TenantID: mainTenant, Keyword: "qwen3.5:9b",
	}, 1, 0)
	if err != nil || len(models) == 0 {
		t.Fatalf("seed model unavailable - migrations/seed not applied: %v", err)
	}
	modelID := models[0].ID

	mux := http.NewServeMux()
	h := handler.NewModelsAdminHandler(nil, repo)
	mux.Handle("GET /api/v1/models/{id}/capabilities", http.HandlerFunc(h.Capabilities))

	call := func(tenant string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/models/"+modelID+"/capabilities?tenant_id="+tenant, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}

	w := call(mainTenant)
	if w.Code != http.StatusOK {
		t.Fatalf("capabilities endpoint: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Code string `json:"code"`
		Data struct {
			ModelID      string   `json:"model_id"`
			SourceTags   []string `json:"source_tags"`
			Capabilities struct {
				MaxContextTokens int64 `json:"max_context_tokens"`
				Metadata         struct {
					Source string `json:"source"`
				} `json:"metadata"`
				States map[string]string `json:"states"`
			} `json:"capabilities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Code != "OK" || resp.Data.ModelID != modelID {
		t.Fatalf("unexpected payload: %s", w.Body.String())
	}
	if !strings.HasPrefix(resp.Data.Capabilities.Metadata.Source, "model_registry:") {
		t.Fatalf("capability source must be registry: %+v", resp.Data.Capabilities)
	}
	if resp.Data.Capabilities.MaxContextTokens <= 0 {
		t.Fatalf("context window must be returned: %+v", resp.Data.Capabilities)
	}

	if w := call("aaaaaaaa-0000-0000-0000-000000000001"); w.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant capability read must be rejected: status=%d", w.Code)
	}
}
