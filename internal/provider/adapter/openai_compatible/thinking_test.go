package openai_compatible

import (
	"encoding/json"
	"testing"

	"github.com/modelflow/modelflow/internal/provider/types"
)

// TestBuildChatRequestThinkingDisabledForReasoning 验证云推理模型默认关闭思考：
// 请求体必须带 thinking:type=disabled，让 max_tokens 全部用于正文，
// 避免思考阶段吃满预算导致 content 为空。
func TestBuildChatRequestThinkingDisabledForReasoning(t *testing.T) {
	req := types.ProviderRequest{
		Model:     "deepseek-v4-1-flash-economy-261017",
		Reasoning: true,
		MaxTokens: intPtr(8000), // 实测该预算会被思考吃满
	}
	body, err := json.Marshal(buildChatRequest(req, false))
	if err != nil {
		t.Fatal(err)
	}
	var back chatRequest
	if err := json.Unmarshal(body, &back); err != nil {
		t.Fatal(err)
	}
	if back.Thinking == nil {
		t.Fatalf("thinking should be set for reasoning model: %s", body)
	}
	if back.Thinking.Type != "disabled" {
		t.Errorf("thinking.type = %q, want disabled: %s", back.Thinking.Type, body)
	}
}

// TestBuildChatRequestOmitsThinkingForNonReasoning 验证非推理模型不发送 thinking 字段
// （兼容所有 OpenAI 兼容服务，避免上游因未知字段报错）。
func TestBuildChatRequestOmitsThinkingForNonReasoning(t *testing.T) {
	req := types.ProviderRequest{Model: "gpt-4o", Reasoning: false}
	body, err := json.Marshal(buildChatRequest(req, false))
	if err != nil {
		t.Fatal(err)
	}
	if stringContains(string(body), "thinking") {
		t.Errorf("thinking must be omitted for non-reasoning model: %s", body)
	}
}

// TestBuildChatRequestSmallBudgetReasoning 验证小预算 + 推理模型也关闭思考
// （DisableThinking 与 Reasoning 同时命中时行为一致）。
func TestBuildChatRequestSmallBudgetReasoning(t *testing.T) {
	req := types.ProviderRequest{Model: "deepseek-r1", Reasoning: true, DisableThinking: true}
	body, err := json.Marshal(buildChatRequest(req, true))
	if err != nil {
		t.Fatal(err)
	}
	var back chatRequest
	if err := json.Unmarshal(body, &back); err != nil {
		t.Fatal(err)
	}
	if back.Thinking == nil || back.Thinking.Type != "disabled" {
		t.Errorf("small budget reasoning should disable thinking: %s", body)
	}
}

func intPtr(n int) *int { return &n }

func stringContains(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
