// Package hunyuanplan implements Provider adapters for Tencent Hunyuan on
// TokenHub: standard pay-as-you-go API and Token Plan subscription.
//
// Both use OpenAI-compatible Chat Completions endpoints, but keys and quotas
// are independent. TokenHub pay-as-you-go keys are created in the TokenHub
// console and drawn from the account balance; Token Plan keys (sk-tp-) are
// generated in the subscription page and drawn from subscription credits.
// Registering two provider types makes the distinction visible in the admin UI.
//
// Hunyuan's Hy4/Hy3 models accept the standard thinking.type:"disabled" used
// by the generic adapter to avoid empty content on small max_tokens budgets,
// so no request-body mutator is needed. Anthropic Messages compatibility is
// available at the gateway ingress (/v1/messages); the upstream call still
// goes through this OpenAI-compatible adapter.
package hunyuanplan

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

const (
	// paygProbeModel is a Hunyuan flagship model available after activation.
	paygProbeModel = "hy4-flash"
	// tokenPlanProbeModel is available in both common and Hy Token Plan tiers.
	tokenPlanProbeModel = "hy4-flash"
)

// Adapter delegates to the OpenAI-compatible adapter with a Hunyuan-specific
// name, keeping logs and health checks identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// NewPayg creates an adapter for TokenHub pay-as-you-go calls.
func NewPayg(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.HunyuanPaygBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeHunyuanPayg),
		baseURL,
		timeout,
		nil,
		openai_compatible.ChatHealthProbe(paygProbeModel).WithStaticModels(types.HunyuanPaygModels()),
	)}
}

// NewTokenPlan creates an adapter for Token Plan subscription calls.
func NewTokenPlan(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.HunyuanTokenPlanBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeHunyuanTokenPlan),
		baseURL,
		timeout,
		nil,
		openai_compatible.ChatHealthProbe(tokenPlanProbeModel).WithStaticModels(types.HunyuanTokenPlanModels()),
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeHunyuanPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewPayg(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
	service.RegisterAdapterFactory(types.ProviderTypeHunyuanTokenPlan, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewTokenPlan(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
}

func timeoutFrom(cfg *types.ProviderConfig) time.Duration {
	timeout := 120 * time.Second
	if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
		timeout = time.Duration(t) * time.Second
	}
	return timeout
}
