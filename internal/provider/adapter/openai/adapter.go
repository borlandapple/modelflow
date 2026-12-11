// Package openai implements the Provider adapter for OpenAI's public API.
// It is a thin wrapper over the OpenAI-compatible protocol with a fixed
// provider name and base URL.
package openai

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

const (
	providerName   = "openai"
	defaultBaseURL = "https://api.openai.com/v1"
)

// Adapter implements Provider for OpenAI. It delegates all calls to the
// openai_compatible implementation with OpenAI-specific defaults.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates a new OpenAI adapter pointing at the official API endpoint.
func New(timeout time.Duration) *Adapter {
	return &Adapter{
		Adapter: openai_compatible.NewWithName(providerName, defaultBaseURL, timeout),
	}
}

// NewWithBaseURL overrides the default base URL (useful for proxies or mocks).
func NewWithBaseURL(baseURL string, timeout time.Duration) *Adapter {
	return &Adapter{
		Adapter: openai_compatible.NewWithName(providerName, baseURL, timeout),
	}
}

// Name returns "openai".
func (a *Adapter) Name() string { return providerName }

// --- auto-registration via init() ---

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeOpenAI, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		timeout := 120 * time.Second
		if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
			timeout = time.Duration(t) * time.Second
		}
		if cfg.BaseURL != "" && cfg.BaseURL != defaultBaseURL {
			return NewWithBaseURL(cfg.BaseURL, timeout), nil
		}
		return New(timeout), nil
	})
}
