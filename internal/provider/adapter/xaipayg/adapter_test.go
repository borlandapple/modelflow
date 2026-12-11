package xaipayg

import (
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestXaiRegistrationAndURL(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeXaiPayg); got != types.XaiPaygBaseURL {
		t.Fatalf("default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	if !registered[types.ProviderTypeXaiPayg] {
		t.Error("xai_payg not registered")
	}
	a := New("", 3*time.Second)
	if a.Name() != string(types.ProviderTypeXaiPayg) || a.BaseURL() != types.XaiPaygBaseURL {
		t.Errorf("name=%q baseURL=%q", a.Name(), a.BaseURL())
	}
}
