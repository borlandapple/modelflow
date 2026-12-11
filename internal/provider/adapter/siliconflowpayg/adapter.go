// Package siliconflowpayg implements the Provider adapter for SiliconFlow
// pay-as-you-go (OpenAI-compatible /v1).
package siliconflowpayg

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	"github.com/modelflow/modelflow/internal/provider/adapter/paygcommon"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// probeModel is a widely available hosted model for the credential probe.
const probeModel = "Qwen/Qwen3-8B"

// Adapter delegates to the OpenAI-compatible adapter with a SiliconFlow-specific
// name so logs and health checks stay identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates a SiliconFlow adapter. Empty baseURL uses the official endpoint.
func New(baseURL string, timeout time.Duration) *Adapter {
	return &Adapter{Adapter: paygcommon.New(
		types.ProviderTypeSiliconflowPayg, baseURL, types.SiliconflowPaygBaseURL,
		probeModel, types.SiliconflowPaygModels(), timeout,
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeSiliconflowPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return New(cfg.BaseURL, paygcommon.Timeout(cfg)), nil
	})
}
