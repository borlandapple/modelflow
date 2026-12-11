package types

import (
	"math"
	"testing"
)

func TestDimensionWeightsSumToOne(t *testing.T) {
	sum := DimensionWeightSteps + DimensionWeightReasoning + DimensionWeightConstraints +
		DimensionWeightInput + DimensionWeightDomain + DimensionWeightOutput +
		DimensionWeightContext + DimensionWeightPrecision
	if math.Abs(sum-1.0) > 1e-9 {
		t.Fatalf("8 dimension weights sum = %.10f, want 1.0", sum)
	}
}

func TestComplexityDimensionsWeightedScore(t *testing.T) {
	tests := []struct {
		name string
		d    ComplexityDimensions
		want float64
	}{
		{
			name: "document formula sample",
			d: ComplexityDimensions{
				Steps: 50, Reasoning: 70, Constraints: 30, Input: 20,
				Domain: 40, Output: 10, Context: 60, Precision: 80,
			},
			want: 45.5, // 10+14+4.5+2+4+1+6+4
		},
		{
			name: "all max",
			d: ComplexityDimensions{
				Steps: 100, Reasoning: 100, Constraints: 100, Input: 100,
				Domain: 100, Output: 100, Context: 100, Precision: 100,
			},
			want: 100,
		},
		{
			name: "zero value",
			d:    ComplexityDimensions{},
			want: 0,
		},
		{
			name: "out of range is clamped per dimension",
			d: ComplexityDimensions{
				Steps: 200, Reasoning: -10, Constraints: 100, Input: 0,
				Domain: 0, Output: 0, Context: 0, Precision: 0,
			},
			want: 20 + 0 + 15, // 20*1.0 + 0 + 100*0.15
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.d.WeightedScore()
			if math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("WeightedScore() = %.4f, want %.4f", got, tt.want)
			}
			if got < 0 || got > 100 {
				t.Errorf("WeightedScore() = %.4f out of [0,100]", got)
			}
		})
	}
}

func TestLevelForConfidence(t *testing.T) {
	tests := []struct {
		conf float64
		want ConfidenceLevel
	}{
		{-0.1, ConfidenceVeryLow},
		{0.0, ConfidenceVeryLow},
		{0.39, ConfidenceVeryLow},
		{0.40, ConfidenceLow},
		{0.64, ConfidenceLow},
		{0.65, ConfidenceMedium},
		{0.84, ConfidenceMedium},
		{0.85, ConfidenceHigh},
		{1.0, ConfidenceHigh},
		{1.5, ConfidenceHigh},
	}
	for _, tt := range tests {
		if got := LevelForConfidence(tt.conf); got != tt.want {
			t.Errorf("LevelForConfidence(%.2f) = %s, want %s", tt.conf, got, tt.want)
		}
	}
}

func TestConfidenceEvidenceValue(t *testing.T) {
	tests := []struct {
		name string
		e    ConfidenceEvidence
		want float64
	}{
		{"document formula", ConfidenceEvidence{Strength: 0.9, Consistency: 0.8, Completeness: 0.7}, 0.504},
		{"all one", ConfidenceEvidence{Strength: 1, Consistency: 1, Completeness: 1}, 1},
		{"clamped", ConfidenceEvidence{Strength: 2, Consistency: 0.5, Completeness: -1}, 0},
		{"zero value", ConfidenceEvidence{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.e.Value()
			if math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("Value() = %.4f, want %.4f", got, tt.want)
			}
			if got < 0 || got > 1 {
				t.Errorf("Value() = %.4f out of [0,1]", got)
			}
		})
	}
}

func TestTaskProfileResultIsOptional(t *testing.T) {
	// 本期不填充 Result，旧调用方与 JSON 输出保持不变。
	p := TaskProfile{SignalCount: 0, Complexity: ComplexityTrivial}
	if p.Result != nil {
		t.Errorf("Result should be nil until phase two, got %+v", p.Result)
	}
}
