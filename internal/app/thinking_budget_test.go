package app

import (
	"testing"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
)

func TestThinkingDisabledForBudget(t *testing.T) {
	cases := []struct {
		name string
		max  *int
		want bool
	}{
		{"nil 不关闭", nil, false},
		{"0 不关闭", intPtr(0), false},
		{"16 关闭", intPtr(16), true},
		{"256 关闭（边界）", intPtr(256), true},
		{"257 不关闭", intPtr(257), false},
		{"512 不关闭", intPtr(512), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := thinkingDisabledForBudget(c.max); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestToProviderRequestPropagatesDisableThinking(t *testing.T) {
	req := gwife.ChatRequest{
		Messages:  []gwife.Message{{Role: "user", Content: "hi"}},
		MaxTokens: intPtr(16),
	}
	got := toProviderRequest(req, "qwen3.5:9b", false, false)
	if !got.DisableThinking {
		t.Error("small budget should set DisableThinking=true")
	}

	req.MaxTokens = intPtr(512)
	got = toProviderRequest(req, "qwen3.5:9b", false, false)
	if got.DisableThinking {
		t.Error("large budget should not set DisableThinking")
	}
}

func TestWithThinkingHint(t *testing.T) {
	if got := withThinkingHint(nil, false); len(got) != 0 {
		t.Errorf("no hint expected, got %v", got)
	}
	got := withThinkingHint([]string{"routed to x"}, true)
	if len(got) != 2 || got[0] != "routed to x" {
		t.Fatalf("unexpected warnings: %v", got)
	}
	if want := "thinking disabled: max_tokens <= 256 (budget floor for reasoning models)"; got[1] != want {
		t.Errorf("hint = %q, want %q", got[1], want)
	}
}

// 确保 ProviderRequest 的零值仍向后兼容（未显式开启时不影响其他 Provider）。
func TestProviderRequestZeroValueDisableThinking(t *testing.T) {
	var pr providertypes.ProviderRequest
	if pr.DisableThinking {
		t.Error("zero value must not disable thinking")
	}
}

// 推理模型标记必须从 route 透传到 ProviderRequest，云适配器据此关闭思考。
func TestToProviderRequestPropagatesReasoning(t *testing.T) {
	req := gwife.ChatRequest{
		Messages:  []gwife.Message{{Role: "user", Content: "hi"}},
		MaxTokens: intPtr(8000), // 大预算：DisableThinking=false，但仍需关闭推理模型思考
	}
	got := toProviderRequest(req, "deepseek-v4-1-flash-economy-261017", false, true)
	if !got.Reasoning {
		t.Error("reasoning flag should be propagated to ProviderRequest")
	}
	if got.DisableThinking {
		t.Error("large budget should not set small-budget DisableThinking")
	}

	got = toProviderRequest(req, "gpt-4o", false, false)
	if got.Reasoning {
		t.Error("non-reasoning model must not set Reasoning")
	}
}

// 从 model_registry.capabilities 解析推理能力（规范标签 + 历史短标签）。
func TestRouteReasoningFromCaps(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"规范标签", `["chat","supports_reasoning"]`, true},
		{"历史短标签", `["chat","reasoning"]`, true},
		{"thinking 标签", `["thinking"]`, true},
		{"无推理标签", `["chat","supports_code"]`, false},
		{"空数组", `[]`, false},
		{"非法 JSON", `not json`, false},
		{"空字节", ``, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := routeReasoningFromCaps([]byte(c.raw)); got != c.want {
				t.Errorf("routeReasoningFromCaps(%q) = %v, want %v", c.raw, got, c.want)
			}
		})
	}
}

func intPtr(n int) *int { return &n }
