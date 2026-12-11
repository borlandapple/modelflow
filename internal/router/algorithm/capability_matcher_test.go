package algorithm

import (
	"testing"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

func TestRequiredCapabilities(t *testing.T) {
	p := rtypes.TaskProfile{NeedsCode: true, NeedsJSON: true, NeedsTools: true, NeedsVision: true}
	got := RequiredCapabilities(p)
	want := []string{rtypes.CapSupportsCode, rtypes.CapSupportsJSONOutput, rtypes.CapSupportsTools, rtypes.CapSupportsImages}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %s, want %s", i, got[i], want[i])
		}
	}
	if RequiredCapabilities(rtypes.TaskProfile{}) != nil {
		t.Error("empty profile should require nothing")
	}
}

func TestMatchCapabilities(t *testing.T) {
	full := &rtypes.ModelCandidate{Capabilities: []string{
		rtypes.CapSupportsCode, rtypes.CapSupportsJSONOutput, rtypes.CapSupportsTools,
	}}
	chatOnly := &rtypes.ModelCandidate{Capabilities: []string{"streaming"}}
	unknown := &rtypes.ModelCandidate{Capabilities: nil}

	tests := []struct {
		name       string
		cand       *rtypes.ModelCandidate
		required   []string
		wantExcl   bool
		wantReason string
	}{
		{"无要求通过", chatOnly, nil, false, ""},
		{"全覆盖通过", full, []string{rtypes.CapSupportsCode}, false, ""},
		{"缺代码能力排除", chatOnly, []string{rtypes.CapSupportsCode}, true, "capability_missing:supports_code"},
		{"未知能力软通过", unknown, []string{rtypes.CapSupportsCode}, false, ""},
		{"多个要求第一个即排除", chatOnly, []string{rtypes.CapSupportsCode, rtypes.CapSupportsTools}, true, "capability_missing:supports_code"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := MatchCapabilities(tt.cand, tt.required)
			if r.Excluded != tt.wantExcl {
				t.Errorf("Excluded = %v, want %v", r.Excluded, tt.wantExcl)
			}
			if r.Reason != tt.wantReason {
				t.Errorf("Reason = %q, want %q", r.Reason, tt.wantReason)
			}
		})
	}
}

// TestMatchCapabilities_SeedShortLabels 验证 model_registry 种子使用的短标签
// （code/json_output/tool_call/vision/reasoning）能匹配分析器的 supports_* 要求。
// 这是 qwen3.5:9b 等健康模型在代码/JSON 类请求中被误杀的根因回归。
func TestMatchCapabilities_SeedShortLabels(t *testing.T) {
	qwen := &rtypes.ModelCandidate{Capabilities: []string{
		"chat", "json_output", "code", "tool_call", "reasoning",
	}}
	gpt := &rtypes.ModelCandidate{Capabilities: []string{"code", "tool_call", "json_output", "vision"}}

	cases := []struct {
		name     string
		cand     *rtypes.ModelCandidate
		required []string
	}{
		{"qwen 代码", qwen, []string{rtypes.CapSupportsCode}},
		{"qwen JSON", qwen, []string{rtypes.CapSupportsJSONOutput}},
		{"qwen 工具", qwen, []string{rtypes.CapSupportsTools}},
		{"gpt 视觉", gpt, []string{rtypes.CapSupportsImages}},
		{"gpt 全能力", gpt, []string{rtypes.CapSupportsCode, rtypes.CapSupportsJSONOutput, rtypes.CapSupportsTools, rtypes.CapSupportsImages}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if r := MatchCapabilities(tt.cand, tt.required); r.Excluded {
				t.Errorf("unexpected exclusion: %+v", r)
			}
		})
	}

	// 真正的缺失仍须排除：chat-only 模型不应通过代码能力过滤。
	chatOnly := &rtypes.ModelCandidate{Capabilities: []string{"chat"}}
	if r := MatchCapabilities(chatOnly, []string{rtypes.CapSupportsCode}); !r.Excluded {
		t.Error("chat-only model must be excluded for code request")
	}
}
