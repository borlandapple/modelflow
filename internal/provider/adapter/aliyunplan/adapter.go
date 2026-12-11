// Package aliyunplan implements Provider adapters for Alibaba Cloud Model
// Studio billing plans: Token Plan, Coding Plan and pay-as-you-go.
//
// All three expose OpenAI-compatible endpoints but use billing-specific API
// keys and base URLs that must not be mixed. Protocol handling is delegated to
// the openai_compatible adapter; the only upstream difference handled here is
// Bailian's non-standard thinking switch: enable_thinking instead of thinking.
package aliyunplan

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// Adapter delegates to the OpenAI-compatible adapter with a Bailian-specific
// request body rewrite. Keeping a distinct name makes logs identifiable.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates a Token Plan adapter (kept for callers and tests that predate
// the other billing types). An empty baseURL falls back to the official
// Beijing OpenAI-compatible endpoint.
func New(baseURL string, timeout time.Duration) *Adapter {
	return NewWithType(types.ProviderTypeAliyunTokenPlan, baseURL, timeout)
}

// NewWithType creates an adapter for any of the three Bailian billing types.
// An empty baseURL falls back to that type's official endpoint.
func NewWithType(pt types.ProviderType, baseURL string, timeout time.Duration) *Adapter {
	if baseURL == "" {
		baseURL = types.DefaultBaseURL(pt)
		if baseURL == "" {
			baseURL = types.AliyunTokenPlanBaseURL
		}
	}
	// Coding Plan is a subscription gateway that may not implement GET /models.
	// Probe with a minimal chat call so a valid key is not reported as a false
	// 401, matching the Volcengine plan handling.
	var probe openai_compatible.HealthProbeConfig
	if pt == types.ProviderTypeAliyunCodingPlan {
		probe = openai_compatible.ChatHealthProbe("qwen3-coder-plus")
	}
	return &Adapter{Adapter: openai_compatible.NewWithOptions(
		string(pt),
		baseURL,
		timeout,
		bailianBodyMutator,
		probe,
	)}
}

// bailianBodyMutator rewrites the generic thinking control to Bailian's
// top-level enable_thinking so reasoning tokens are not spent on the answer.
func bailianBodyMutator(body map[string]any, req types.ProviderRequest) {
	if req.Reasoning || req.DisableThinking {
		delete(body, "thinking")
		body["enable_thinking"] = false
	}
}

func init() {
	// Token Plan, Coding Plan and pay-as-you-go share the protocol adapter but
	// keep distinct registered types so the admin UI can preset endpoints and
	// warn about key/URL mixing.
	for _, pt := range []types.ProviderType{
		types.ProviderTypeAliyunTokenPlan,
		types.ProviderTypeAliyunCodingPlan,
		types.ProviderTypeAliyunPayg,
	} {
		registered := pt
		service.RegisterAdapterFactory(registered, func(cfg *types.ProviderConfig) (iface.Provider, error) {
			return NewWithType(registered, cfg.BaseURL, timeoutFrom(cfg)), nil
		})
	}
}

func timeoutFrom(cfg *types.ProviderConfig) time.Duration {
	timeout := 120 * time.Second
	if t, ok := cfg.Config["timeout_seconds"].(float64); ok && t > 0 {
		timeout = time.Duration(t) * time.Second
	}
	return timeout
}
