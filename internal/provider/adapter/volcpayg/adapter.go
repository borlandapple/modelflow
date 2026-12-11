// Package volcpayg implements the Provider adapter for Volcengine Ark standard
// pay-as-you-go (OpenAI-compatible /v3). It is distinct from the Agent/Coding
// Plan types because the billing key and endpoint differ.
package volcpayg

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	"github.com/modelflow/modelflow/internal/provider/adapter/paygcommon"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// probeModel is a generally available Doubao model for the credential probe.
const probeModel = "doubao-seed-2-1-pro-260915"

// Adapter delegates to the OpenAI-compatible adapter with an Ark-PAYG-specific
// name so logs and health checks stay identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates an Ark pay-as-you-go adapter. Empty baseURL uses the official
// Beijing endpoint.
func New(baseURL string, timeout time.Duration) *Adapter {
	return &Adapter{Adapter: paygcommon.New(
		types.ProviderTypeVolcPayg, baseURL, types.VolcPaygBaseURL,
		probeModel, types.VolcPaygModels(), timeout,
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeVolcPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return New(cfg.BaseURL, paygcommon.Timeout(cfg)), nil
	})
}
