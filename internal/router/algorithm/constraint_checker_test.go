package algorithm

import (
	"context"
	"errors"
	"strings"
	"testing"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

func TestCheckHardConstraints(t *testing.T) {
	cand := &rtypes.ModelCandidate{
		ModelID: "m1", ProviderID: "p1", ContextWindow: 8000, HealthStatus: "healthy",
	}

	tests := []struct {
		name        string
		cand        *rtypes.ModelCandidate
		cost        float64
		in          ConstraintInput
		wantReasons []string
	}{
		{"全部通过", cand, 0.01, ConstraintInput{InputTokens: 1000, ExpectedOutput: 500}, nil},
		{"窗口不足", cand, 0.01, ConstraintInput{InputTokens: 7000, ExpectedOutput: 1500}, []string{"context_window_exceeded"}},
		{"窗口刚好", cand, 0.01, ConstraintInput{InputTokens: 7500, ExpectedOutput: 500}, nil},
		{"零窗口不限制", &rtypes.ModelCandidate{ContextWindow: 0, HealthStatus: "healthy"}, 0, ConstraintInput{InputTokens: 999999}, nil},
		{"provider不健康", &rtypes.ModelCandidate{ProviderID: "p1", ContextWindow: 8000, HealthStatus: "unhealthy"}, 0, ConstraintInput{}, []string{"provider_unhealthy"}},
		{"熔断打开", cand, 0, ConstraintInput{OpenProviders: map[string]bool{"p1": true}}, []string{"circuit_open"}},
		{"degraded允许", &rtypes.ModelCandidate{ContextWindow: 8000, HealthStatus: "degraded"}, 0, ConstraintInput{}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reasons := CheckHardConstraints(context.Background(), tt.cand, tt.cost, tt.in)
			if len(tt.wantReasons) == 0 {
				if len(reasons) != 0 {
					t.Fatalf("want no reasons, got %v", reasons)
				}
				return
			}
			if len(reasons) != len(tt.wantReasons) {
				t.Fatalf("got %v, want prefixes %v", reasons, tt.wantReasons)
			}
			for i, prefix := range tt.wantReasons {
				if !strings.HasPrefix(reasons[i], prefix) {
					t.Errorf("reason[%d] = %q, want prefix %q", i, reasons[i], prefix)
				}
			}
		})
	}
}

func TestPrivacyHardConstraint(t *testing.T) {
	cloud := &rtypes.ModelCandidate{ModelID: "m-cloud", ProviderID: "p-openai", ContextWindow: 8000, HealthStatus: "healthy", IsCloud: true}
	local := &rtypes.ModelCandidate{ModelID: "m-local", ProviderID: "p-ollama", ContextWindow: 8000, HealthStatus: "healthy", IsCloud: false}

	tests := []struct {
		name       string
		cand       *rtypes.ModelCandidate
		sensitive  bool
		allowCloud bool
		wantBlock  bool
	}{
		{"敏感+禁云端→过滤云端", cloud, true, false, true},
		{"敏感+允许云端→放行", cloud, true, true, false},
		{"非敏感+禁云端→放行", cloud, false, false, false},
		{"敏感+禁云端→本地放行", local, true, false, false},
		{"非敏感+允许云端→放行", local, false, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reasons := CheckHardConstraints(context.Background(), tt.cand, 0.01, ConstraintInput{
				InputTokens: 100, ExpectedOutput: 200,
				Sensitive: tt.sensitive, AllowCloud: tt.allowCloud,
			})
			blocked := false
			for _, r := range reasons {
				if strings.HasPrefix(r, "filtered_by=privacy") {
					blocked = true
				}
			}
			if blocked != tt.wantBlock {
				t.Fatalf("privacy block = %v, want %v (reasons=%v)", blocked, tt.wantBlock, reasons)
			}
		})
	}
}

func TestBudgetCheckExcludes(t *testing.T) {
	cand := &rtypes.ModelCandidate{ModelID: "m1", ProviderID: "p1", ContextWindow: 8000, HealthStatus: "healthy"}
	in := ConstraintInput{
		BudgetCheck: func(_ context.Context, modelID string, cost float64) error {
			if cost > 0.5 {
				return errors.New("budget exceeded")
			}
			return nil
		},
	}
	if reasons := CheckHardConstraints(context.Background(), cand, 0.9, in); len(reasons) != 1 || !strings.HasPrefix(reasons[0], "budget_exceeded") {
		t.Errorf("expected budget_excluded, got %v", reasons)
	}
	if reasons := CheckHardConstraints(context.Background(), cand, 0.1, in); len(reasons) != 0 {
		t.Errorf("expected pass, got %v", reasons)
	}
}
