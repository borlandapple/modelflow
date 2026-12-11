// Package xaipayg implements the Provider adapter for xAI Grok pay-as-you-go
// (OpenAI-compatible /v1).
package xaipayg

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	"github.com/modelflow/modelflow/internal/provider/adapter/paygcommon"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// probeModel is a generally available Grok model for the credential probe.
const probeModel = "grok-3"

// Adapter delegates to the OpenAI-compatible adapter with an xAI-specific name
// so logs and health checks stay identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates an xAI adapter. Empty baseURL uses the official endpoint.
func New(baseURL string, timeout time.Duration) *Adapter {
	return &Adapter{Adapter: paygcommon.New(
		types.ProviderTypeXaiPayg, baseURL, types.XaiPaygBaseURL,
		probeModel, types.XaiPaygModels(), timeout,
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeXaiPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return New(cfg.BaseURL, paygcommon.Timeout(cfg)), nil
	})
}
