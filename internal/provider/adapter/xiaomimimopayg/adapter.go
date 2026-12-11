// Package xiaomimimopayg implements the Provider adapter for Xiaomi MiMo
// pay-as-you-go (OpenAI-compatible /v1). Token Plan subscriptions use the same
// model IDs with a different base_url and a tp-/ttp- key, which users can set
// manually in the admin page.
package xiaomimimopayg

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	"github.com/modelflow/modelflow/internal/provider/adapter/paygcommon"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// probeModel is a generally available MiMo model for the credential probe.
const probeModel = "mimo-v2-flash"

// Adapter delegates to the OpenAI-compatible adapter with a MiMo-specific name
// so logs and health checks stay identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates a MiMo adapter. Empty baseURL uses the official endpoint.
func New(baseURL string, timeout time.Duration) *Adapter {
	return &Adapter{Adapter: paygcommon.New(
		types.ProviderTypeXiaomiMimoPayg, baseURL, types.XiaomiMimoPaygBaseURL,
		probeModel, types.XiaomiMimoPaygModels(), timeout,
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeXiaomiMimoPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return New(cfg.BaseURL, paygcommon.Timeout(cfg)), nil
	})
}
