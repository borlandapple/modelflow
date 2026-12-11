package validator

import (
	"testing"
)

func findCheck(checks []Check, name string) *Check {
	for i := range checks {
		if checks[i].Name == name {
			return &checks[i]
		}
	}
	return nil
}

func TestValidateFormat(t *testing.T) {
	tests := []struct {
		name       string
		output     string
		format     string
		wantPass   map[string]bool // checkName → expected passed
		wantParsed bool
	}{
		{"空输出", "   ", "json", map[string]bool{"empty_output": false}, false},
		{"有效 JSON", `{"a":1}`, "json", map[string]bool{"json_parse": true, "fence_closure": true}, true},
		{"非法 JSON", `{a:1}`, "json", map[string]bool{"json_parse": false}, false},
		{"重复键 JSON", `{"a":1,"a":2}`, "json", map[string]bool{"json_parse": false}, false},
		{"json 围栏包裹", "```json\n{\"a\":1}\n```", "json", map[string]bool{"json_parse": true}, true},
		{"多个顶层值", `{"a":1}{"b":2}`, "json", map[string]bool{"json_parse": false}, false},
		{"围栏未闭合", "```go\nfmt.Println(1)", "", map[string]bool{"fence_closure": false}, false},
		{"纯文本不猜 JSON", "{ weird }", "", map[string]bool{"fence_closure": true}, false},
		{"markdown 格式不查 JSON", "not json at all", "markdown", map[string]bool{"fence_closure": true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checks, parsed := ValidateFormat(tt.output, tt.format)
			for name, wantPass := range tt.wantPass {
				c := findCheck(checks, name)
				if c == nil {
					t.Errorf("missing check %q in %+v", name, checks)
					continue
				}
				if c.Passed != wantPass {
					t.Errorf("check %s passed = %v, want %v (%s)", name, c.Passed, wantPass, c.Detail)
				}
			}
			if tt.wantParsed && parsed == nil {
				t.Error("expected parsed value, got nil")
			}
			if !tt.wantParsed && parsed != nil {
				t.Errorf("expected no parsed value, got %#v", parsed)
			}
		})
	}
}

func TestExtractCodeBlocks(t *testing.T) {
	out := "intro\n```Go\npackage main\n```\nmid\n```python\nprint(1)\n```\n"
	blocks := ExtractCodeBlocks(out)
	if len(blocks) != 2 {
		t.Fatalf("want 2 blocks, got %d", len(blocks))
	}
	if blocks[0].Language != "go" || blocks[1].Language != "python" {
		t.Errorf("langs = %q, %q (want lowercased go/python)", blocks[0].Language, blocks[1].Language)
	}
	if blocks[0].Content != "package main\n" {
		t.Errorf("content = %q", blocks[0].Content)
	}
	if ContainsCode("no code here") {
		t.Error("ContainsCode false positive")
	}
	if !ContainsCode(out) {
		t.Error("ContainsCode miss")
	}
}
