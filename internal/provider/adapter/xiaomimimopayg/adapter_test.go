package xiaomimimopayg

import (
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

func TestXiaomiMimoRegistrationAndURL(t *testing.T) {
	if got := types.DefaultBaseURL(types.ProviderTypeXiaomiMimoPayg); got != types.XiaomiMimoPaygBaseURL {
		t.Fatalf("default = %q", got)
	}
	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}
	if !registered[types.ProviderTypeXiaomiMimoPayg] {
		t.Error("xiaomi_mimo_payg not registered")
	}
	a := New("", 3*time.Second)
	if a.Name() != string(types.ProviderTypeXiaomiMimoPayg) || a.BaseURL() != types.XiaomiMimoPaygBaseURL {
		t.Errorf("name=%q baseURL=%q", a.Name(), a.BaseURL())
	}
}
