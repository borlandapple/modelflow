// Package paygcommon provides the shared construction logic for the
// OpenAI-compatible pay-as-you-go provider adapters (SiliconFlow, Gemini,
// xAI, OpenRouter, MiMo, Ark standard PAYG, ...).
//
// These vendors all speak the OpenAI Chat Completions protocol and expose a
// usable GET /v1/models, but a static catalog is still attached as an offline
// fallback so "sync models" and health probes work when that endpoint is
// unavailable (newly created keys, restricted scopes, transient outages).
package paygcommon

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// New builds an OpenAI-compatible adapter for one pay-as-you-go vendor.
// An empty baseURL falls back to the vendor's official endpoint. The probe
// model is used only for the minimal chat-completions credential check.
func New(
	providerType types.ProviderType,
	baseURL string,
	defaultURL string,
	probeModel string,
	catalog []types.Model,
	timeout time.Duration,
) *openai_compatible.Adapter {
	if baseURL == "" {
		baseURL = defaultURL
	}
	return openai_compatible.NewWithOptions(
		string(providerType),
		baseURL,
		timeout,
		nil, // no body mutator: these vendors accept the standard thinking:disabled control
		openai_compatible.ChatHealthProbe(probeModel).WithStaticModels(catalog),
	)
}

// Timeout reads the optional timeout_seconds from the provider config,
// defaulting to 120s. Kept here so every thin adapter resolves it identically.
func Timeout(cfg *types.ProviderConfig) time.Duration {
	timeout := 120 * time.Second
	if cfg != nil {
		if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
			timeout = time.Duration(t) * time.Second
		}
	}
	return timeout
}
