// Package minimaxplan implements Provider adapters for MiniMax: standard
// pay-as-you-go API and M Plan (subscription, formerly Coding/Token Plan).
//
// Both use the same OpenAI-compatible host but different API keys with
// independent billing identities: sk-api- keys draw the prepaid balance while
// sk-cp- subscription keys draw the M Plan quota. They are registered as
// distinct provider types so the admin UI can warn about key/URL mixing.
//
// Thinking behavior differs by model (verified against the official OpenAI-
// compatible chat-completions docs, 2026-11-30):
//   - MiniMax-M3.1-Flash: thinking is forced on; `thinking.type:"disabled"`
//     returns HTTP 400. Use `reasoning_effort` (low/medium/high/xhigh/max) to
//     control depth instead. "none" is also rejected by Flash.
//   - MiniMax-M3 and M2.x: `disabled` is accepted and skips thinking, which is
//     exactly how we avoid an empty `content` on small token budgets.
//
// The mutator therefore rewrites `disabled` to `adaptive` ONLY for the forced-
// thinking model, preserving the ability to switch thinking off on the others.
// MiniMax also deprecated `max_tokens` in favor of `max_completion_tokens`.
// Anthropic Messages compatibility is at the gateway ingress (/v1/messages).
package minimaxplan

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

const (
	probeModel = "MiniMax-M3.1-Flash"
	// forcedThinkingModel is the only MiniMax model that rejects thinking:disabled.
	// All other models (M3, M2.x, ...) accept disabled to skip the think phase.
	forcedThinkingModel = "MiniMax-M3.1-Flash"
)

// Adapter delegates to the OpenAI-compatible adapter with a MiniMax-specific name.
type Adapter struct {
	*openai_compatible.Adapter
}

// NewPayg creates an adapter for the MiniMax standard API (pay-as-you-go).
func NewPayg(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.MinimaxPaygBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeMinimaxPayg), baseURL, timeout,
		minimaxBodyMutator,
		openai_compatible.ChatHealthProbe(probeModel).WithStaticModels(types.MinimaxPaygModels()),
	)}
}

// NewMPlan creates an adapter for the MiniMax M Plan subscription.
func NewMPlan(baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.MinimaxMPlanBaseURL
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(types.ProviderTypeMinimaxMPlan), baseURL, timeout,
		minimaxBodyMutator,
		openai_compatible.ChatHealthProbe(probeModel).WithStaticModels(types.MinimaxMPlanModels()),
	)}
}

// minimaxBodyMutator adapts the generic request body to MiniMax specifics:
//   - M3.1-Flash (forced thinking) rejects thinking:disabled and reasoning_effort
//     "none" with HTTP 400; rewrite to "adaptive" / "low" for that model only.
//     Other MiniMax models keep "disabled" so the think phase can be skipped.
//   - max_tokens is deprecated; use max_completion_tokens.
//
// reasoning_effort (low/medium/high/xhigh/max) is passed through untouched for
// non-forced models. MiniMax defaults Flash to "max", which is left as-is unless
// a caller explicitly sends "none".
func minimaxBodyMutator(body map[string]any, req types.ProviderRequest) {
	model := req.Model
	if model == "" {
		model, _ = body["model"].(string)
	}
	forced := model == forcedThinkingModel

	if thinking, ok := body["thinking"].(map[string]any); ok {
		t, _ := thinking["type"].(string)
		if t == "disabled" && forced {
			thinking["type"] = "adaptive"
		}
	}
	if forced {
		if effort, ok := body["reasoning_effort"].(string); ok && effort == "none" {
			body["reasoning_effort"] = "low"
		}
	}
	if v, ok := body["max_tokens"]; ok {
		delete(body, "max_tokens")
		// Do not clobber a caller-supplied max_completion_tokens.
		if _, exists := body["max_completion_tokens"]; !exists {
			body["max_completion_tokens"] = v
		}
	}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeMinimaxPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewPayg(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
	service.RegisterAdapterFactory(types.ProviderTypeMinimaxMPlan, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return NewMPlan(cfg.BaseURL, timeoutFrom(cfg)), nil
	})
}

func timeoutFrom(cfg *types.ProviderConfig) time.Duration {
	timeout := 120 * time.Second
	if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
		timeout = time.Duration(t) * time.Second
	}
	return timeout
}
