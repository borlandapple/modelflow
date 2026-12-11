package service

import (
	"context"
	"testing"

	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	"github.com/modelflow/modelflow/internal/quality/repository"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

type fakeProfileLookup struct {
	p     *repository.Profile
	err   error
	calls int
}

func (f *fakeProfileLookup) Get(_ context.Context, _, _, _, _ string) (*repository.Profile, error) {
	f.calls++
	return f.p, f.err
}

func qualityReq() qiface.QualityRequest {
	return qiface.QualityRequest{
		TenantID: "t-1", ModelID: "m-1", ModelOutput: "hello",
		RequiredKeywords: []string{"hello"}, RequiredSections: []string{"结论"},
	}
}

func TestDimensionsWithoutProfileUseStaticScore(t *testing.T) {
	res, err := newSvc().Evaluate(context.Background(), qualityReq())
	if err != nil {
		t.Fatal(err)
	}
	// 结构段 fence_closure 通过(100) + 语义段 keyword 通过/section 失败(50)
	// → 静态口径 (50*100 + 30*50)/80 = 81.25
	if res.Score != 81.25 || res.RuleScore == nil || *res.RuleScore != 81.25 {
		t.Fatalf("static score = %v (rule=%v), want 81.25", res.Score, res.RuleScore)
	}
	if res.TaskType != qtypes.TaskTypeGeneral || res.ProfileSamples != 0 {
		t.Errorf("task/profile metadata = %q/%d", res.TaskType, res.ProfileSamples)
	}
	if len(res.Dimensions) != len(qtypes.AllDimensions) {
		t.Fatalf("dimensions = %d, want %d", len(res.Dimensions), len(qtypes.AllDimensions))
	}
	byName := map[string]qtypes.DimensionScore{}
	for _, d := range res.Dimensions {
		byName[d.Name] = d
	}
	if c := byName[string(qtypes.DimConstraint)]; c.Skipped || c.Score != 100 {
		t.Errorf("constraint dimension = %+v", c)
	}
	if c := byName[string(qtypes.DimCompleteness)]; c.Skipped || c.Score != 0 {
		t.Errorf("completeness dimension = %+v", c)
	}
	if c := byName[string(qtypes.DimFactual)]; !c.Skipped {
		t.Errorf("factual dimension should be skipped without signals: %+v", c)
	}
	if res.SuggestedAction != qtypes.ActionRetrySame {
		t.Errorf("suggested action = %s, want retry_same_model", res.SuggestedAction)
	}
}

func TestProfileWeightsOverrideStaticScore(t *testing.T) {
	profile := &repository.Profile{
		SampleCount: 5, ProfileVersion: "v1",
		DimensionWeights: map[string]float64{string(qtypes.DimCompleteness): 0.9, string(qtypes.DimConstraint): 0.1},
	}
	lookup := &fakeProfileLookup{p: profile}
	svc := NewQualityService(nil, 0)
	svc.UseProfiles(lookup)
	res, err := svc.Evaluate(context.Background(), qualityReq())
	if err != nil {
		t.Fatal(err)
	}
	if lookup.calls != 1 {
		t.Errorf("profile lookup calls = %d", lookup.calls)
	}
	if res.Score != 10 || res.RuleScore == nil || *res.RuleScore != 81.25 {
		t.Errorf("profile override score=%v rule=%v, want 10/81.25", res.Score, res.RuleScore)
	}
	if res.ProfileSamples != 5 || res.ProfileVersion != "v1" {
		t.Errorf("profile metadata = %s/%d", res.ProfileVersion, res.ProfileSamples)
	}
	if res.Passed || res.FailureCategory != qtypes.CategoryRuleViolation ||
		res.SuggestedAction != qtypes.ActionReject {
		t.Errorf("profile override must affect pass/category/action: %+v", res)
	}
}

func TestLowSampleProfileAndExplicitWeights(t *testing.T) {
	t.Run("below threshold ignored", func(t *testing.T) {
		lookup := &fakeProfileLookup{p: &repository.Profile{
			SampleCount: 4, DimensionWeights: map[string]float64{string(qtypes.DimCompleteness): 1},
		}}
		svc := NewQualityService(nil, 0)
		svc.UseProfiles(lookup)
		res, err := svc.Evaluate(context.Background(), qualityReq())
		if err != nil {
			t.Fatal(err)
		}
		if res.Score != 81.25 || res.ProfileSamples != 0 {
			t.Errorf("low sample profile should not override: %+v", res)
		}
	})

	t.Run("explicit weights win", func(t *testing.T) {
		lookup := &fakeProfileLookup{p: &repository.Profile{
			SampleCount: 20, DimensionWeights: map[string]float64{string(qtypes.DimCompleteness): 1},
		}}
		svc := NewQualityService(nil, 0)
		svc.UseProfiles(lookup)
		req := qualityReq()
		req.DimensionWeights = map[string]float64{string(qtypes.DimConstraint): 1}
		res, err := svc.Evaluate(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Score != 100 || res.ProfileSamples != 0 {
			t.Errorf("explicit weights must win over profile weights: %+v", res)
		}
		for _, d := range res.Dimensions {
			if d.Name == string(qtypes.DimConstraint) && d.Weight != 1 {
				t.Errorf("explicit weight not reflected: %+v", d)
			}
		}
	})
}

func TestEffectiveTaskType(t *testing.T) {
	cases := []struct {
		req  qiface.QualityRequest
		want string
	}{
		{qiface.QualityRequest{TaskType: "qa", OutputFormat: "json"}, qtypes.TaskTypeQA},
		{qiface.QualityRequest{JSONSchema: map[string]any{"type": "object"}}, qtypes.TaskTypeJSON},
		{qiface.QualityRequest{CodeLanguage: "go"}, qtypes.TaskTypeCode},
		{qiface.QualityRequest{}, qtypes.TaskTypeGeneral},
	}
	for _, tc := range cases {
		if got := effectiveTaskType(tc.req); got != tc.want {
			t.Errorf("effectiveTaskType(%+v) = %q, want %q", tc.req, got, tc.want)
		}
	}
}
