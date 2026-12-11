// Package volcplan implements Provider adapters for Volcengine Ark subscription plans.
//
// Both Agent Plan and Coding Plan expose an OpenAI-compatible Chat Completions
// endpoint, but they use plan-specific API keys (not regular Ark platform keys)
// and dedicated base URLs. Both facts are encoded here as distinct provider
// types with fixed default base URLs, while all protocol handling is delegated
// to the openai_compatible adapter.
package volcplan

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

const (
	agentPlanName  = "volc_agent_plan"
	codingPlanName = "volc_coding_plan"
	planProbeModel = "ark-code-latest"
)

// Adapter delegates to the OpenAI-compatible adapter with a plan-specific name
// and default base URL. Keeping a distinct name makes logs and health checks
// identifiable per plan.
type Adapter struct {
	*openai_compatible.Adapter
}

// NewAgentPlan creates an adapter for Ark Agent Plan.
func NewAgentPlan(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.VolcAgentPlanBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		agentPlanName, baseURL, timeout, nil,
		openai_compatible.ChatHealthProbe(planProbeModel).WithStaticModels(types.VolcPlanModels()),
	)}
}

// NewCodingPlan creates an adapter for Ark Coding Plan.
func NewCodingPlan(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.VolcCodingPlanBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		codingPlanName, baseURL, timeout, nil,
		openai_compatible.ChatHealthProbe(planProbeModel).WithStaticModels(types.VolcPlanModels()),
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeVolcAgentPlan, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewAgentPlan(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
	service.RegisterAdapterFactory(types.ProviderTypeVolcCodingPlan, func(cfg *types.ProviderConfig) (iface.Provider, error) {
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
