// Package provider wires together the Provider module components.
//
// This module is the orchestration layer for all external LLM service
// adapters (Ollama, OpenAI, DeepSeek, OpenAI Compatible). It manages
// provider lifecycle, secret decryption, circuit breakers, health checks,
// and routes calls to the correct adapter.
//
// Consumers (Application, Router) depend on iface.ProviderManager.
package provider

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/provider/handler"
	"github.com/modelflow/modelflow/internal/provider/repository"
	"github.com/modelflow/modelflow/internal/provider/service"

	// Each adapter package calls service.RegisterAdapterFactory in its init().
	_ "github.com/modelflow/modelflow/internal/provider/adapter/aliyunplan"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/anthropicpayg"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/baiduplan"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/deepseek"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/geminipayg"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/glmplan"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/hunyuanplan"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/kimiplan"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/minimaxplan"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/ollama"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/openai"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/openrouterpayg"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/siliconflowpayg"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/volcplan"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/volcpayg"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/xaipayg"
	_ "github.com/modelflow/modelflow/internal/provider/adapter/xiaomimimopayg"
)

// Module is the fully assembled Provider module.
type Module struct {
	repo      *repository.ProviderRepo
	models    *repository.ModelRegistryRepo
	secret    *service.SecretManager
	manager   *service.ProviderManager
	healthSvc *service.HealthScheduler
}

// New creates a fully assembled Provider module.
// Adapters self-register via init() side-effect imports.
func New(db *database.DB, cfg *config.Config) (*Module, error) {
	repo := repository.NewProviderRepo(db)

	secret, err := service.NewSecretManager(db, cfg.Crypto.MasterKey)
	if err != nil {
		return nil, fmt.Errorf("create secret manager: %w", err)
	}

	manager := service.NewProviderManager(repo, secret)
	healthSvc := service.NewHealthScheduler(manager, repo)

	slog.Info("provider module initialized",
		"registered_adapters", service.RegisteredTypes())

	return &Module{
		repo:      repo,
		models:    repository.NewModelRegistryRepo(db),
		secret:    secret,
		manager:   manager,
		healthSvc: healthSvc,
	}, nil
}

// LoadFromDB loads all enabled provider configs from the database
// and registers them with the manager. Should be called after New().
func (m *Module) LoadFromDB(ctx context.Context) error {
	configs, err := m.repo.List(ctx, "", true) // all tenants, enabled only
	if err != nil {
		return fmt.Errorf("load providers from DB: %w", err)
	}

	loaded := 0
	for _, cfg := range configs {
		if err := m.manager.RegisterConfig(ctx, cfg); err != nil {
			slog.Warn("failed to register provider from DB",
				"provider_id", cfg.ID, "name", cfg.Name, "error", err)
			continue
		}
		loaded++
	}

	slog.Info("providers loaded from DB", "count", loaded)
	return nil
}

// Start begins background maintenance (health scheduler).
func (m *Module) Start(ctx context.Context) {
	m.healthSvc.Start(ctx)
}

// Stop terminates background maintenance gracefully.
func (m *Module) Stop() {
	m.healthSvc.Stop()
}

// Manager returns the ProviderManager (the iface.ProviderManager implementation).
func (m *Module) Manager() *service.ProviderManager { return m.manager }

// Secret returns the SecretManager.
func (m *Module) Secret() *service.SecretManager { return m.secret }

// Repo returns the ProviderRepo (for handler wiring).
func (m *Module) Repo() *repository.ProviderRepo { return m.repo }

// Handler returns a configured ProviderHandler for management API routes.
func (m *Module) Handler() *handler.ProviderHandler {
	return handler.NewProviderHandler(m.manager, m.secret, m.repo)
}

// RegisterRoutes wires Provider management API routes onto an http.ServeMux.
// This is called by cmd/api after assembling the full application.
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	h := m.Handler()

	mux.Handle("GET /api/v1/providers", http.HandlerFunc(h.List))
	mux.Handle("POST /api/v1/providers", http.HandlerFunc(h.Create))
	mux.Handle("GET /api/v1/providers/{id}", http.HandlerFunc(h.Get))
	mux.Handle("PUT /api/v1/providers/{id}", http.HandlerFunc(h.Update))
	mux.Handle("DELETE /api/v1/providers/{id}", http.HandlerFunc(h.Delete))
	mux.Handle("POST /api/v1/providers/{id}/toggle", http.HandlerFunc(h.Toggle))
	mux.Handle("POST /api/v1/providers/{id}/test", http.HandlerFunc(h.TestConnection))
	mux.Handle("GET /api/v1/providers/{id}/health", http.HandlerFunc(h.Health))

	mh := handler.NewModelsAdminHandler(m.manager, m.models)
	mux.Handle("GET /api/v1/models", http.HandlerFunc(mh.List))
	mux.Handle("GET /api/v1/models/count", http.HandlerFunc(mh.ListCount))
	mux.Handle("POST /api/v1/models", http.HandlerFunc(mh.Create))
	mux.Handle("GET /api/v1/models/{id}", http.HandlerFunc(mh.Get))
	mux.Handle("GET /api/v1/models/{id}/capabilities", http.HandlerFunc(mh.Capabilities))
	mux.Handle("PUT /api/v1/models/{id}", http.HandlerFunc(mh.Update))
	mux.Handle("DELETE /api/v1/models/{id}", http.HandlerFunc(mh.Delete))
	mux.Handle("POST /api/v1/models/batch-delete", http.HandlerFunc(mh.BatchDelete))
	mux.Handle("POST /api/v1/models/{id}/restore", http.HandlerFunc(mh.Restore))
	mux.Handle("POST /api/v1/models/sync", http.HandlerFunc(mh.Sync))

	slog.Info("provider management routes registered")
}
