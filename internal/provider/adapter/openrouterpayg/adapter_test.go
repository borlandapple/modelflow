package openrouterpayg

import (
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestOpenrouterRegistrationAndURL(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeOpenrouterPayg); got != types.OpenrouterPaygBaseURL {
		t.Fatalf("default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	if !registered[types.ProviderTypeOpenrouterPayg] {
		t.Error("openrouter_payg not registered")
	}
	a := New("", 3*time.Second)
	if a.Name() != string(types.ProviderTypeOpenrouterPayg) || a.BaseURL() != types.OpenrouterPaygBaseURL {
		t.Errorf("name=%q baseURL=%q", a.Name(), a.BaseURL())
	}
}
