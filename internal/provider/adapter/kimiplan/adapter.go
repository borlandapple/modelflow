// Package kimiplan implements Provider adapters for Kimi (Moonshot AI):
// standard pay-as-you-go API and Kimi Code membership subscription.
//
// Both expose OpenAI-compatible Chat Completions endpoints, but use different
// API keys and base URLs with independent billing (prepaid balance vs. Kimi
// Code subscription quota). They are registered as distinct provider types.
//
// Kimi K3-series models fix temperature=1.0 and top_p=0.95 and do not accept a
// `thinking` field (they always reason, controlled by reasoning_effort), so the
// body mutator strips those fields to avoid upstream 400 errors. Anthropic
// Messages compatibility is provided at the gateway ingress (/v1/messages).
package kimiplan

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

const (
	paygProbeModel       = "kimi-k3.1-pro"
	codingPlanProbeModel = "k3.1-pro"
)

// Adapter delegates to the OpenAI-compatible adapter with a Kimi-specific name.
type Adapter struct {
	*openai_compatible.Adapter
}

// NewPayg creates an adapter for the Kimi standard API (pay-as-you-go).
func NewPayg(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.KimiPaygBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeKimiPayg), baseURL, timeout,
		kimiBodyMutator,
		openai_compatible.ChatHealthProbe(paygProbeModel).WithStaticModels(types.KimiPaygModels()),
	)}
}

// NewCodingPlan creates an adapter for the Kimi Code membership subscription.
func NewCodingPlan(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.KimiCodingPlanBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeKimiCodingPlan), baseURL, timeout,
		kimiBodyMutator,
		openai_compatible.ChatHealthProbe(codingPlanProbeModel).WithStaticModels(types.KimiCodingPlanModels()),
	)}
}

// kimiBodyMutator strips parameters Kimi K3-series rejects. The docs state
// temperature/top_p/n are fixed for K3 and K2.7 Code, and K3 does not accept
// the `thinking` field. Removing them is safe for older models too (they fall
// back to upstream defaults). reasoning_effort, when supplied by callers via
// config passthrough, is left intact.
func kimiBodyMutator(body map[string]any, req types.ProviderRequest) {
	delete(body, "temperature")
	delete(body, "top_p")
	delete(body, "n")
	delete(body, "thinking")
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeKimiPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewPayg(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
	service.RegisterAdapterFactory(types.ProviderTypeKimiCodingPlan, func(cfg *types.ProviderConfig) (iface.Provider, error) {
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
