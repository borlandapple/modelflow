// Package openrouterpayg implements the Provider adapter for the OpenRouter
// aggregation gateway (OpenAI-compatible /api/v1).
package openrouterpayg

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	"github.com/modelflow/modelflow/internal/provider/adapter/paygcommon"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// probeModel is a widely available routed model for the credential probe.
// OpenRouter proxies hundreds of models; the live GET /v1/models is authoritative.
const probeModel = "deepseek/deepseek-chat"

// Adapter delegates to the OpenAI-compatible adapter with an OpenRouter-specific
// name so logs and health checks stay identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates an OpenRouter adapter. Empty baseURL uses the official endpoint.
func New(baseURL string, timeout time.Duration) *Adapter {
	return &Adapter{Adapter: paygcommon.New(
		types.ProviderTypeOpenrouterPayg, baseURL, types.OpenrouterPaygBaseURL,
		probeModel, types.OpenrouterPaygModels(), timeout,
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeOpenrouterPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return New(cfg.BaseURL, paygcommon.Timeout(cfg)), nil
	})
}
