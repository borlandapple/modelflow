package service

import (
	"math"
	"testing"

	"github.com/modelflow/modelflow/internal/cost/types"
)

func TestCompute(t *testing.T) {
	price := &types.ModelPrice{
		InputPricePer1K:  0.0015,
		OutputPricePer1K: 0.006,
	}

	tests := []struct {
		name         string
		inputTokens  int64
		outputTokens int64
		price        *types.ModelPrice
		wantTotal    float64
	}{
		{"1k input 1k output", 1000, 1000, price, 0.0075},
		{"500/250", 500, 250, price, 0.00225},
		{"zero tokens", 0, 0, price, 0},
		{"no price (local model)", 10000, 10000, nil, 0},
		{"negative clamped", -100, -100, price, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Compute(tt.inputTokens, tt.outputTokens, tt.price)
			if math.Abs(got.TotalCost-tt.wantTotal) > 1e-8 {
				t.Errorf("TotalCost = %v, want %v", got.TotalCost, tt.wantTotal)
			}
			if math.Abs(got.TotalCost-(got.InputCost+got.OutputCost)) > 1e-8 {
				t.Errorf("TotalCost %v != InputCost %v + OutputCost %v",
					got.TotalCost, got.InputCost, got.OutputCost)
			}
		})
	}
}

func TestComputeWithCache(t *testing.T) {
	cached := 0.001
	free := 0.0
	priceWithCache := &types.ModelPrice{
		InputPricePer1K:  0.003,
		OutputPricePer1K: 0.006,
		CachedPricePer1K: &cached,
	}
	priceNoCache := &types.ModelPrice{InputPricePer1K: 0.003, OutputPricePer1K: 0.006}
	priceFreeCache := &types.ModelPrice{
		InputPricePer1K:  0.003,
		OutputPricePer1K: 0.006,
		CachedPricePer1K: &free,
	}

	tests := []struct {
		name     string
		cached   int64
		price    *types.ModelPrice
		wantIn   float64
		wantTotal float64
	}{
		{"cache billed at cache price", 400, priceWithCache, 0.0022, 0.0052},
		{"cache price unset falls back to input price", 400, priceNoCache, 0.003, 0.006},
		{"explicit zero cache price", 400, priceFreeCache, 0.0018, 0.0048},
		{"cache tokens clamped to input", 5000, priceWithCache, 0.001, 0.004},
		{"no cache tokens", 0, priceWithCache, 0.003, 0.006},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeWithCache(1000, 500, tt.cached, tt.price)
			if math.Abs(got.InputCost-tt.wantIn) > 1e-8 {
				t.Errorf("InputCost = %v, want %v", got.InputCost, tt.wantIn)
			}
			if math.Abs(got.TotalCost-tt.wantTotal) > 1e-8 {
				t.Errorf("TotalCost = %v, want %v", got.TotalCost, tt.wantTotal)
			}
		})
	}
}

func TestRound8(t *testing.T) {
	if got := Round8(0.123456789); got != 0.12345679 {
		t.Errorf("Round8 = %v, want 0.12345679", got)
	}
}
