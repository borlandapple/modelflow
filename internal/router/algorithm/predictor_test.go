package algorithm

import (
	"context"
	"testing"

	costtypes "github.com/modelflow/modelflow/internal/cost/types"
)

type fakeMeter struct {
	costs map[string]float64
	err   error
}

func (f *fakeMeter) Predict(ctx context.Context, modelID string, inputTokens, outputTokens int) (*costtypes.Prediction, error) {
	if f.err != nil {
		return nil, f.err
	}
	c, ok := f.costs[modelID]
	if !ok {
		return nil, context.DeadlineExceeded // 模拟无价格错误
	}
	return &costtypes.Prediction{ModelID: modelID, TotalCost: c}, nil
}

func (f *fakeMeter) Record(ctx context.Context, in *costtypes.UsageInput) (*costtypes.UsageRecord, error) {
	panic("unused")
}
func (f *fakeMeter) Query(ctx context.Context, filter costtypes.UsageFilter) ([]*costtypes.UsageRecord, error) {
	panic("unused")
}
func (f *fakeMeter) Summarize(ctx context.Context, filter costtypes.UsageFilter) (*costtypes.UsageSummary, error) {
	panic("unused")
}

func TestCostPredictor(t *testing.T) {
	p := NewCostPredictor(&fakeMeter{costs: map[string]float64{"m1": 0.042}})
	if cost, known := p.Predict(context.Background(), "m1", 1000, 500); cost != 0.042 || !known {
		t.Errorf("predict = (%v, %v), want (0.042, true)", cost, known)
	}
	// 无价格 → known=false
	if cost, known := p.Predict(context.Background(), "missing", 1000, 500); cost != 0 || known {
		t.Errorf("missing price = (%v, %v), want (0, false)", cost, known)
	}
	// nil meter / nil predictor 不 panic
	if _, known := NewCostPredictor(nil).Predict(context.Background(), "m1", 1, 1); known {
		t.Error("nil meter should be unknown")
	}
	var nilP *CostPredictor
	if _, known := nilP.Predict(context.Background(), "m1", 1, 1); known {
		t.Error("nil predictor should be unknown")
	}
}

func TestEstimateLatencyMs(t *testing.T) {
	if got := EstimateLatencyMs(2000, LatencySample{}); got != 2000 {
		t.Errorf("cold start = %d, want 2000", got)
	}
	if got := EstimateLatencyMs(2000, LatencySample{EWMAms: 850, Samples: 12}); got != 850 {
		t.Errorf("with samples = %d, want 850", got)
	}
	if got := EstimateLatencyMs(0, LatencySample{}); got != 2000 {
		t.Errorf("zero cold start falls back to 2000, got %d", got)
	}
}
