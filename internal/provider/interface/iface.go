// Package iface defines the unified Provider interface.
package iface

import (
	"context"

	"github.com/modelflow/modelflow/internal/provider/types"
)

// Provider is the unified interface that all adapters must implement.
// Each adapter (Ollama, OpenAI, DeepSeek, OpenAI Compatible) must satisfy this.
type Provider interface {
	// Name returns the provider type identifier (e.g. "ollama", "openai").
	Name() string

	// Execute runs a non-streaming chat completion.
	Execute(ctx context.Context, req types.ProviderRequest, creds Credentials) (*types.ProviderResult, error)

	// ExecuteStream runs a streaming chat completion, sending chunks through the channel.
	// The channel is closed when streaming completes (success or error).
	ExecuteStream(ctx context.Context, req types.ProviderRequest, creds Credentials, chunkCh chan<- *types.StreamChunk) error

	// HealthCheck probes provider health and returns status.
	// creds carries the decrypted API key: many gateways (Ark/OpenAI-compatible)
	// reject unauthenticated /models probes, so credentials are required here.
	HealthCheck(ctx context.Context, creds Credentials) (*types.HealthCheckResult, error)

	// ListModels returns models available through this provider.
	ListModels(ctx context.Context, creds Credentials) ([]types.Model, error)
}

// Credentials holds decrypted provider secrets at call time only.
// These values are never persisted to logs or disk.
type Credentials struct {
	APIKey  string            // OpenAI-style Bearer token
	BaseURL string            // Override provider base URL if needed
	Extra   map[string]string // provider-specific fields (e.g., OAuth)
}

// ProviderManager manages all providers and routes calls to the correct adapter.
// Implemented by Provider service, consumed by Application/Router modules.
type ProviderManager interface {
	// Execute calls the named provider with the given request.
	Execute(ctx context.Context, providerID string, req types.ProviderRequest) (*types.ProviderResult, error)

	// ExecuteStream calls the named provider with streaming.
	ExecuteStream(ctx context.Context, providerID string, req types.ProviderRequest, chunkCh chan<- *types.StreamChunk) error

	// GetHealth returns the health status of a specific provider.
	GetHealth(ctx context.Context, providerID string) (*types.HealthCheckResult, error)

	// ListHealthy returns IDs of all currently healthy providers.
	ListHealthy(ctx context.Context) ([]string, error)

	// ListModels returns all models across all healthy providers.
	ListModels(ctx context.Context) ([]types.Model, error)

	// RegisterConfig registers or updates a provider configuration.
	RegisterConfig(ctx context.Context, cfg *types.ProviderConfig) error
}
