// Package geminipayg implements the Provider adapter for Google Gemini's
// OpenAI-compatible endpoint (generativelanguage.googleapis.com/v1beta/openai).
package geminipayg

import (
	"time"

	"github.com/modelflow/modelflow/internal/provider/adapter/openai_compatible"
	"github.com/modelflow/modelflow/internal/provider/adapter/paygcommon"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// probeModel is a generally available Gemini model for the credential probe.
const probeModel = "gemini-2.5-flash"

// Adapter delegates to the OpenAI-compatible adapter with a Gemini-specific
// name so logs and health checks stay identifiable per billing type.
type Adapter struct {
	*openai_compatible.Adapter
}

// New creates a Gemini adapter. Empty baseURL uses the official OpenAI-compatible
// endpoint.
func New(baseURL string, timeout time.Duration) *Adapter {
	return &Adapter{Adapter: paygcommon.New(
		types.ProviderTypeGeminiPayg, baseURL, types.GeminiPaygBaseURL,
		probeModel, types.GeminiPaygModels(), timeout,
	)}
}

func init() {
	service.RegisterAdapterFactory(types.ProviderTypeGeminiPayg, func(cfg *types.ProviderConfig) (iface.Provider, error) {
		return New(cfg.BaseURL, paygcommon.Timeout(cfg)), nil
	})
}
