package validator

import "testing"

func TestValidateRules(t *testing.T) {
	if got := ValidateRules("anything", nil, nil); got != nil {
		t.Errorf("no hints should produce no checks, got %v", got)
	}

	output := "## Overview\nThis report covers sales **growth** in Q3.\n## Details\ndata"

	tests := []struct {
		name     string
		kw, sec  []string
		wantPass map[string]bool
	}{
		{"关键词全命中", []string{"sales", "Q3"}, nil, map[string]bool{"keyword:sales": true, "keyword:Q3": true}},
		{"关键词大小写不敏感", []string{"GROWTH"}, nil, map[string]bool{"keyword:GROWTH": true}},
		{"关键词缺失", []string{"inventory"}, nil, map[string]bool{"keyword:inventory": false}},
		{"章节命中", nil, []string{"Overview"}, map[string]bool{"section:Overview": true}},
		{"章节缺失但正文兜底", nil, []string{"sales"}, map[string]bool{"section:sales": true}},
		{"章节彻底缺失", nil, []string{"Summary"}, map[string]bool{"section:Summary": false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checks := ValidateRules(output, tt.kw, tt.sec)
			for name, want := range tt.wantPass {
				c := findCheck(checks, name)
				if c == nil {
					t.Errorf("missing %q in %+v", name, checks)
					continue
				}
				if c.Passed != want {
					t.Errorf("%s passed=%v want=%v", name, c.Passed, want)
				}
			}
		})
	}
}
