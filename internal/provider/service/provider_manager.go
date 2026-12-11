package service

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/modelflow/modelflow/internal/observability/tracing"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/repository"
	"github.com/modelflow/modelflow/internal/provider/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// providerEntry holds a registered provider adapter + config + circuit breaker.
type providerEntry struct {
	cfg     *types.ProviderConfig
	adapter iface.Provider
	circuit *CircuitBreaker
}

// ProviderManager is the orchestrator that manages all providers.
// Implements iface.ProviderManager interface.
type ProviderManager struct {
	mu      sync.RWMutex
	entries map[string]*providerEntry // key = provider_id

	repo   *repository.ProviderRepo
	secret *SecretManager

	// healthSvc is set by Start() — nil until initialized
	healthSvc *HealthScheduler
	// tracer is the OTLP tracer (nil = disabled). All Start calls are nil-safe.
	tracer *tracing.Tracer
}

// SetTracer injects the OTLP tracer (nil = disabled, zero overhead).
func (m *ProviderManager) SetTracer(t *tracing.Tracer) { m.tracer = t }

// NewProviderManager creates a new manager.
func NewProviderManager(repo *repository.ProviderRepo, secret *SecretManager) *ProviderManager {
	return &ProviderManager{
		entries: map[string]*providerEntry{},
		repo:    repo,
		secret:  secret,
	}
}

// RegisterConfig registers or updates a provider configuration.
// The adapter is selected from registered factory functions (see RegisterAdapterFactory).
func (m *ProviderManager) RegisterConfig(ctx context.Context, cfg *types.ProviderConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	factory, ok := adapterFactories[cfg.ProviderType]
	if !ok {
		return fmt.Errorf("provider type not registered: %s", cfg.ProviderType)
	}

	adapter, err := factory(cfg)
	if err != nil {
		return fmt.Errorf("create adapter: %w", err)
	}

	entry, exists := m.entries[cfg.ID]
	if !exists {
		entry = &providerEntry{
			circuit: NewCircuitBreaker(cfg.ID),
		}
	}
	entry.cfg = cfg
	entry.adapter = adapter
	m.entries[cfg.ID] = entry

	slog.Info("provider registered",
		"provider_id", cfg.ID, "type", cfg.ProviderType, "name", cfg.Name)
	return nil
}

// Deregister removes a provider by ID.
func (m *ProviderManager) Deregister(providerID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, providerID)
	slog.Info("provider deregistered", "provider_id", providerID)
}

// Get returns an entry (internal helper).
func (m *ProviderManager) get(providerID string) (*providerEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	entry, ok := m.entries[providerID]
	if !ok {
		return nil, apperrors.New(apperrors.ErrNotFound, "provider not found: "+providerID, nil)
	}
	if entry.cfg != nil && !entry.cfg.Enabled {
		return nil, apperrors.New(apperrors.ErrForbidden, "provider disabled: "+providerID, nil)
	}
	return entry, nil
}

// Execute routes a non-streaming chat completion to the correct provider.
func (m *ProviderManager) Execute(ctx context.Context, providerID string, req types.ProviderRequest) (*types.ProviderResult, error) {
	ctx, span := m.tracer.Start(ctx, "provider.execute",
		tracing.Attr{Key: "provider.id", Value: providerID},
		tracing.Attr{Key: "model", Value: req.Model},
	)
	defer span.End()

	entry, err := m.get(providerID)
	if err != nil {
		return nil, err
	}

	if !entry.circuit.Allow() {
		return nil, apperrors.New(apperrors.ErrProviderUnavailable,
			"circuit breaker open: "+providerID, nil)
	}

	creds, err := m.secret.GetCredentials(ctx, providerID)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrAuthFailed,
			"load credentials: "+err.Error(), err)
	}

	result, err := entry.adapter.Execute(ctx, req, creds)
	if err != nil {
		entry.circuit.RecordFailure(err.Error())
		return nil, err
	}
	entry.circuit.RecordSuccess()
	return result, nil
}

// ExecuteStream routes a streaming chat completion.
func (m *ProviderManager) ExecuteStream(ctx context.Context, providerID string, req types.ProviderRequest, chunkCh chan<- *types.StreamChunk) error {
	ctx, span := m.tracer.Start(ctx, "provider.execute_stream",
		tracing.Attr{Key: "provider.id", Value: providerID},
		tracing.Attr{Key: "model", Value: req.Model},
	)
	defer span.End()

	entry, err := m.get(providerID)
	if err != nil {
		close(chunkCh)
		return err
	}

	if !entry.circuit.Allow() {
		close(chunkCh)
		return apperrors.New(apperrors.ErrProviderUnavailable,
			"circuit breaker open: "+providerID, nil)
	}

	creds, err := m.secret.GetCredentials(ctx, providerID)
	if err != nil {
		close(chunkCh)
		return apperrors.New(apperrors.ErrAuthFailed,
			"load credentials: "+err.Error(), err)
	}

	err = entry.adapter.ExecuteStream(ctx, req, creds, chunkCh)
	if err != nil {
		entry.circuit.RecordFailure(err.Error())
		return err
	}
	entry.circuit.RecordSuccess()
	return nil
}

// GetHealth returns the cached health status of a provider (doesn't probe).
func (m *ProviderManager) GetHealth(ctx context.Context, providerID string) (*types.HealthCheckResult, error) {
	entry, err := m.get(providerID)
	if err != nil {
		return nil, err
	}

	// Probe live health with decrypted credentials (key-gated gateways reject anonymous probes).
	// 凭据解密失败时必须就地返回：带着空凭据继续探测只会得到上游 401，
	// 把真正的根因（主密钥不匹配 / 密文损坏）伪装成 "API key missing or invalid"。
	creds, credErr := m.secret.GetCredentials(ctx, providerID)
	if credErr != nil {
		msg := "credential unavailable: " + credErr.Error()
		slog.Warn("credential load for health probe failed", "provider_id", providerID, "error", credErr)
		entry.circuit.RecordFailure(msg)
		return &types.HealthCheckResult{
			Status:    types.HealthDegraded,
			Error:     msg,
			CheckedAt: time.Now(),
		}, nil
	}
	result, probeErr := entry.adapter.HealthCheck(ctx, creds)
	if probeErr != nil {
		entry.circuit.RecordFailure(probeErr.Error())
		result.Error = probeErr.Error()
	} else if result.Status == types.HealthHealthy {
		entry.circuit.RecordSuccess()
	} else {
		entry.circuit.RecordFailure(result.Error)
	}
	return result, nil
}

// ListHealthy returns IDs of all currently healthy providers.
func (m *ProviderManager) ListHealthy(ctx context.Context) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var healthy []string
	for id, entry := range m.entries {
		if entry.cfg == nil || !entry.cfg.Enabled {
			continue
		}
		if entry.circuit.State() == types.CircuitClosed {
			healthy = append(healthy, id)
		}
	}
	return healthy, nil
}

// ListModels returns all models across all registered providers.
func (m *ProviderManager) ListModels(ctx context.Context) ([]types.Model, error) {
	m.mu.RLock()
	entries := make([]*providerEntry, 0, len(m.entries))
	for _, e := range m.entries {
		entries = append(entries, e)
	}
	m.mu.RUnlock()

	var all []types.Model
	for _, entry := range entries {
		if entry.cfg == nil || !entry.cfg.Enabled {
			continue
		}
		if entry.circuit.State() == types.CircuitOpen {
			continue
		}
		creds, _ := m.secret.GetCredentials(ctx, entry.cfg.ID)
		models, err := entry.adapter.ListModels(ctx, creds)
		if err != nil {
			slog.Warn("failed to list models from provider",
				"provider_id", entry.cfg.ID, "error", err)
			continue
		}
		for i := range models {
			models[i].ProviderID = entry.cfg.ID
		}
		all = append(all, models...)
	}
	return all, nil
}

// Snapshot returns a status snapshot for all providers (admin/monitoring use).
func (m *ProviderManager) Snapshot() []types.ProviderStatusSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]types.ProviderStatusSnapshot, 0, len(m.entries))
	for id, entry := range m.entries {
		s := entry.circuit.Snapshot()
		if entry.cfg != nil {
			s.ProviderName = entry.cfg.Name
			s.ProviderType = entry.cfg.ProviderType
			s.Health = entry.cfg.HealthStatus
		} else {
			s.ProviderID = id
		}
		out = append(out, s)
	}
	return out
}

// --- Adapter Factory Registration ---

// AdapterFactory creates a Provider adapter from a config.
type AdapterFactory func(cfg *types.ProviderConfig) (iface.Provider, error)

var adapterFactories = map[types.ProviderType]AdapterFactory{}

// RegisterAdapterFactory registers a constructor for a provider type.
// Called by provider adapters via init() functions or by module initialization.
func RegisterAdapterFactory(pType types.ProviderType, factory AdapterFactory) {
	if _, exists := adapterFactories[pType]; exists {
		slog.Warn("adapter factory already registered, replacing", "type", pType)
	}
	adapterFactories[pType] = factory
}

// RegisteredTypes returns all provider type identifiers that have factories.
func RegisteredTypes() []types.ProviderType {
	types := make([]types.ProviderType, 0, len(adapterFactories))
	for t := range adapterFactories {
		types = append(types, t)
	}
	return types
}
