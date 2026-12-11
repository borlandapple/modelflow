package types

import (
	"math"
	"testing"
)

func TestParsePriceInput(t *testing.T) {
	zero := 0.0
	tests := []struct {
		name      string
		in        PriceInput
		want      PriceValues
		wantError bool
	}{
		{
			name: "legacy per 1k",
			in:   PriceInput{InputPricePer1K: 0.002, OutputPricePer1K: 0.006},
			want: PriceValues{Input: 0.002, Output: 0.006},
		},
		{
			name: "per 1m via unit",
			in:   PriceInput{PriceUnit: "1m", InputPricePer1K: 2, OutputPricePer1K: 6},
			want: PriceValues{Input: 0.002, Output: 0.006},
		},
		{
			name: "per 1m via dedicated fields",
			in:   PriceInput{InputPricePer1M: 1.5, OutputPricePer1M: 4.5},
			want: PriceValues{Input: 0.0015, Output: 0.0045},
		},
		{
			name: "explicit zero cached price",
			in:   PriceInput{PriceUnit: "1m", InputPricePer1K: 2, OutputPricePer1K: 6, CachedPricePer1K: &zero},
			want: PriceValues{Input: 0.002, Output: 0.006, Cached: 0, CachedSet: true},
		},
		{
			name: "cached price per 1m",
			in: func() PriceInput {
				v := 0.5
				return PriceInput{InputPricePer1M: 2, OutputPricePer1M: 6, CachedPricePer1M: &v}
			}(),
			want: PriceValues{Input: 0.002, Output: 0.006, Cached: 0.0005, CachedSet: true},
		},
		{
			name:      "negative",
			in:        PriceInput{InputPricePer1K: -1},
			wantError: true,
		},
		{
			name:      "unknown unit",
			in:        PriceInput{PriceUnit: "1g", InputPricePer1K: 1},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePriceInput(tt.in)
			if tt.wantError {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(got.Input-tt.want.Input) > 1e-12 ||
				math.Abs(got.Output-tt.want.Output) > 1e-12 ||
				math.Abs(got.Cached-tt.want.Cached) > 1e-12 || got.CachedSet != tt.want.CachedSet {
				t.Fatalf("values = %+v, want %+v", got, tt.want)
			}
		})
	}
}
