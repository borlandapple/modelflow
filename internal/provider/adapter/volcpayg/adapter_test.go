package volcpayg

import (
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestVolcPaygRegistrationAndURL(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeVolcPayg); got != types.VolcPaygBaseURL {
		t.Fatalf("default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	if !registered[types.ProviderTypeVolcPayg] {
		t.Error("volc_payg not registered")
	}
	a := New("", 3*time.Second)
	if a.Name() != string(types.ProviderTypeVolcPayg) || a.BaseURL() != types.VolcPaygBaseURL {
		t.Errorf("name=%q baseURL=%q", a.Name(), a.BaseURL())
	}
}
