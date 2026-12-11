package evaluator

import (
	"math"
	"testing"
)

func TestComputeBenefit(t *testing.T) {
	tests := []struct {
		name              string
		tokensSaved       int64
		pricePer1K        float64
		optCost           float64
		wantGross         float64
		wantNet           float64
		wantPriceSource   string
	}{
		{"纯规则无价格", 100, 0, 0, 0, 0, "unpriced"},
		{"纯规则有价格", 100, 0.5, 0, 0.05, 0.05, "priced"},
		{"智能优化正收益", 1000, 1, 0.2, 1, 0.8, "priced"},
		{"智能优化负收益", 100, 1, 0.5, 0.1, -0.4, "priced"},
		{"无价格但有优化成本", 100, 0, 0.3, 0, -0.3, "unpriced"},
		{"Token反增", -200, 1, 0, -0.2, -0.2, "priced"},
		{"精度保留8位", 1000, 0.00000003, 0, 0.00000003, 0.00000003, "priced"},
		{"负单价视为无价格", 100, -1, 0, 0, 0, "unpriced"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeBenefit(tt.tokensSaved, tt.pricePer1K, tt.optCost)
			if math.Abs(got.GrossSaving-tt.wantGross) > 1e-9 {
				t.Errorf("gross = %v, want %v", got.GrossSaving, tt.wantGross)
			}
			if math.Abs(got.NetSaving-tt.wantNet) > 1e-9 {
				t.Errorf("net = %v, want %v", got.NetSaving, tt.wantNet)
			}
			if got.PriceSource != tt.wantPriceSource {
				t.Errorf("price_source = %s, want %s", got.PriceSource, tt.wantPriceSource)
			}
			if got.Currency != "USD" {
				t.Errorf("currency = %s, want USD", got.Currency)
			}
		})
	}
}

func TestComputeBenefitNoNaN(t *testing.T) {
	got := ComputeBenefit(100, math.NaN(), math.Inf(1))
	if math.IsNaN(got.NetSaving) || math.IsInf(got.NetSaving, 0) {
		t.Fatalf("benefit must be finite: %+v", got)
	}
}
