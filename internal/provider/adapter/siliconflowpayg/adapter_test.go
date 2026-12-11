package siliconflowpayg

import (
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestSiliconflowRegistrationAndURL(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeSiliconflowPayg); got != types.SiliconflowPaygBaseURL {
		t.Fatalf("default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	if !registered[types.ProviderTypeSiliconflowPayg] {
		t.Error("siliconflow_payg not registered")
	}
	a := New("", 3*time.Second)
	if a.Name() != string(types.ProviderTypeSiliconflowPayg) || a.BaseURL() != types.SiliconflowPaygBaseURL {
		t.Errorf("name=%q baseURL=%q", a.Name(), a.BaseURL())
	}
}
