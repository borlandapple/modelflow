// Package baiduplan implements Provider adapters for Baidu Qianfan billing
// plans: standard pay-as-you-go API and Token Plan subscription.
//
// Both expose OpenAI-compatible Chat Completions endpoints, but the API keys
// and quotas are independent: the pay-as-you-go endpoint (/v2) consumes the
// account balance while the Token Plan endpoint (/v2/tokenplan/team) consumes
// subscription credits. They are registered as distinct provider types so the
// admin UI can warn about key/URL mixing.
//
// Thinking control differs by model (Qianfan "深度思考" docs, 2026-11-30):
//   - ernie-5.5-flash-preview, glm-5.3 and glm-5.3-flash only support
//     thinking.type:"enabled"; sending "disabled" returns HTTP 400.
//   - ernie-light-dt-1.0 and the DeepSeek models accept "disabled".
//
// The mutator therefore drops an unsupported "disabled" field instead of
// letting the generic adapter's reasoning control break those models. For the
// two ERNIE models that expose reasoning_effort we prefer "low" to keep the
// reasoning phase short and preserve content within small max_tokens budgets.
// Anthropic Messages compatibility is provided at the gateway ingress layer;
// upstream calls from both ingress protocols use this OpenAI-compatible path.
package baiduplan

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

const (
	// paygProbeModel is a Qianfan pay-as-you-go chat model that is stable enough
	// for a one-token health probe.
	paygProbeModel = "deepseek-v3.2"
	// tokenPlanProbeModel is available in every documented Token Plan tier.
	tokenPlanProbeModel = "deepseek-v3.2"
)

// Adapter delegates to the OpenAI-compatible adapter with a Qianfan-specific
// name, keeping logs and health checks identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// NewPayg creates an adapter for the Qianfan standard API (pay-as-you-go).
func NewPayg(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.BaiduPaygBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeBaiduPayg),
		baseURL,
		timeout,
		baiduBodyMutator,
		openai_compatible.ChatHealthProbe(paygProbeModel).WithStaticModels(types.BaiduPaygModels()),
	)}
}

// NewTokenPlan creates an adapter for Qianfan Token Plan subscriptions.
func NewTokenPlan(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.BaiduTokenPlanBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeBaiduTokenPlan),
		baseURL,
		timeout,
		baiduBodyMutator,
		openai_compatible.ChatHealthProbe(tokenPlanProbeModel).WithStaticModels(types.BaiduTokenPlanModels()),
	)}
}

// baiduBodyMutator normalizes thinking parameters for Qianfan models that
// cannot switch thinking off. It is intentionally conservative: only the
// documented "enabled-only" models are rewritten, and no sampling parameters
// are touched because Qianfan applies per-model fixed values.
func baiduBodyMutator(body map[string]any, req types.ProviderRequest) {
	model := req.Model
	if model == "" {
		model, _ = body["model"].(string)
	}
	enabledOnly := model == "ernie-5.5-flash-preview" || model == "glm-5.3" || model == "glm-5.3-flash"
	if enabledOnly {
		if thinking, ok := body["thinking"].(map[string]any); ok {
			if t, _ := thinking["type"].(string); t == "disabled" {
				delete(body, "thinking")
			}
		}
	}
	// These two ERNIE models reject thinking_budget but accept reasoning_effort,
	// where "low" means the shortest supported reasoning phase. Do not override
	// a caller-supplied value.
	if model == "ernie-5.5-flash-preview" || model == "ernie-light-dt-1.0" {
		if _, exists := body["reasoning_effort"]; !exists {
			body["reasoning_effort"] = "low"
		}
	}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeBaiduPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewPayg(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
	service.RegisterAdapterFactory(types.ProviderTypeBaiduTokenPlan, func(cfg *types.ProviderConfig) (iface.Provider, error) {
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
