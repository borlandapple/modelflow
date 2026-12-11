package types

import "testing"

func TestSuggestAction(t *testing.T) {
	cases := []struct {
		name string
		in   SuggestionInput
		want SuggestedAction
	}{
		{"clean pass", SuggestionInput{Passed: true, Category: CategoryNone, Score: 95}, ActionAccept},
		{"structure error", SuggestionInput{Category: CategoryStructureError, Score: 0}, ActionChangePrompt},
		{"code failed", SuggestionInput{Category: CategoryCodeTestFailed, Score: 60}, ActionUpgrade},
		{"judge inconclusive", SuggestionInput{JudgeResult: "inconclusive", Score: 80}, ActionHumanReview},
		{"judge unavailable", SuggestionInput{JudgeResult: "unavailable"}, ActionHumanReview},
		{"judge failed", SuggestionInput{JudgeResult: "fail", Score: 50}, ActionUpgrade},
		{"semantic poor", SuggestionInput{Category: CategorySemanticPoor, Score: 60}, ActionUpgrade},
		{"severe rule violation", SuggestionInput{Category: CategoryRuleViolation, Score: 20}, ActionReject},
		{"minor rule violation", SuggestionInput{Category: CategoryRuleViolation, Score: 70}, ActionRetrySame},
		{"partial", SuggestionInput{Category: CategoryPartialOK, Score: 80}, ActionRetrySame},
		{"unknown", SuggestionInput{Category: CategoryUnknown}, ActionHumanReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SuggestAction(tc.in); got != tc.want {
				t.Fatalf("SuggestAction() = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSuggestActionColumnRoundTrip(t *testing.T) {
	for _, a := range []SuggestedAction{ActionAccept, ActionRetrySame, ActionUpgrade,
		ActionChangePrompt, ActionHumanReview, ActionReject, ActionStop} {
		if got := ActionFromColumn(a.ColumnValue()); got != a {
			t.Errorf("round trip %s = %s", a, got)
		}
	}
	if got := ActionFromColumn("bogus"); got != ActionAccept {
		t.Errorf("unknown action = %s, want accept", got)
	}
}

func TestDefaultDimensionWeights(t *testing.T) {
	for _, task := range []string{TaskTypeGeneral, TaskTypeCode, TaskTypeJSON, TaskTypeQA,
		TaskTypeSummarization, "unknown-task"} {
		w := DefaultDimensionWeights(task)
		sum := 0.0
		for _, d := range AllDimensions {
			v, ok := w[string(d)]
			if !ok || v <= 0 {
				t.Fatalf("task %s missing/invalid weight for %s: %v", task, d, w)
			}
			sum += v
		}
		if sum < 0.999 || sum > 1.001 {
			t.Errorf("task %s weights sum = %v", task, sum)
		}
	}
	if DefaultDimensionWeights(TaskTypeCode)[string(DimFactual)] <=
		DefaultDimensionWeights(TaskTypeGeneral)[string(DimFactual)] {
		t.Error("code generation should weight executable verification higher")
	}
}

func TestNormalizeDimensionWeights(t *testing.T) {
	got, ok := NormalizeDimensionWeights(map[string]float64{
		string(DimSemantic): 3, string(DimStructure): 1, "bogus": 100, string(DimFactual): -1,
	})
	if !ok {
		t.Fatal("valid weights rejected")
	}
	if len(got) != 2 || got[string(DimSemantic)] != 0.75 || got[string(DimStructure)] != 0.25 {
		t.Errorf("normalized = %v", got)
	}
	if _, ok := NormalizeDimensionWeights(map[string]float64{"bogus": 1}); ok {
		t.Error("unknown-only weights must be rejected")
	}
	if _, ok := NormalizeDimensionWeights(nil); ok {
		t.Error("empty weights must be rejected")
	}
}

func TestDimensionForCheck(t *testing.T) {
	cases := []struct {
		section, name string
		want          Dimension
	}{
		{SectionStructure, "json_parse", DimStructure},
		{SectionStructure, "json_schema", DimStructure},
		{SectionSemantic, "keyword:foo", DimConstraint},
		{SectionSemantic, "section:结论", DimCompleteness},
		{SectionSemantic, "judge.overall", DimSemantic},
		{SectionCode, "compile:go", DimFactual},
	}
	for _, tc := range cases {
		if got := DimensionForCheck(tc.section, tc.name); got != tc.want {
			t.Errorf("DimensionForCheck(%s,%s) = %s, want %s", tc.section, tc.name, got, tc.want)
		}
	}
}
