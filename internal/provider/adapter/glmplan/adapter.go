// Package glmplan implements Provider adapters for Zhipu GLM billing plans:
// standard pay-as-you-go API and GLM Coding Plan subscription.
//
// Both expose OpenAI-compatible Chat Completions endpoints, but they use
// different API keys and base URLs whose quotas are NOT interchangeable.
// Therefore they are registered as distinct provider types with fixed default
// base URLs. Protocol handling is delegated to the openai_compatible adapter:
// GLM's thinking control uses the standard thinking.type field, which the
// generic adapter already sends for reasoning models.
//
// Anthropic Messages compatibility is provided at the gateway ingress layer
// (POST /v1/messages), which reuses the same ChatService. Upstream calls from
// both ingress protocols go through this OpenAI-compatible adapter.
package glmplan

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

const (
	// paygProbeModel is a free text model on the standard API, so health checks
	// do not consume billable tokens.
	paygProbeModel = "glm-4.7-flash"
	// codingPlanProbeModel is the baseline model every Coding Plan tier can use.
	codingPlanProbeModel = "glm-5.3-flash"
)

// Adapter delegates to the OpenAI-compatible adapter with a GLM-specific name
// and default base URL. Keeping a distinct name makes logs and health checks
// identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// NewPayg creates an adapter for the GLM standard API (pay-as-you-go).
func NewPayg(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.GlmPaygBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeGlmPayg),
		baseURL,
		timeout,
		nil,
		openai_compatible.ChatHealthProbe(paygProbeModel).WithStaticModels(types.GlmPaygModels()),
	)}
}

// NewCodingPlan creates an adapter for the GLM Coding Plan subscription.
func NewCodingPlan(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.GlmCodingPlanBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeGlmCodingPlan),
		baseURL,
		timeout,
		nil,
		openai_compatible.ChatHealthProbe(codingPlanProbeModel).WithStaticModels(types.GlmCodingPlanModels()),
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeGlmPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewPayg(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
	service.RegisterAdapterFactory(types.ProviderTypeGlmCodingPlan, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewCodingPlan(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
}

func timeoutFrom(cfg *types.ProviderConfig) time.Duration {
	timeout := 120 * time.Second
	if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
		timeout = time.Duration(t) * time.Second
	}
	return timeout
}
