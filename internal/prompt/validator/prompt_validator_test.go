package validator

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

func newInput(original, optimized []types.Message) Input {
	return Input{
		Original:        original,
		Optimized:       optimized,
		OriginalTokens:  100,
		OptimizedTokens: 90,
	}
}

func TestValidate_Passes(t *testing.T) {
	msgs := []types.Message{{Role: "system", Content: "你是助手。"}, {Role: "user", Content: "你好"}}
	res := New(types.DefaultRuleConfig()).Validate(newInput(msgs, msgs))
	if !res.Passed {
		t.Fatalf("相同 Prompt 应通过验证：%v", res.Errors)
	}
}

func TestValidate_TokenIncreaseFails(t *testing.T) {
	msgs := []types.Message{{Role: "user", Content: "你好世界"}}
	in := newInput(msgs, msgs)
	in.OptimizedTokens = 120

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("Token 增加时应验证失败")
	}
	if !hasCheckFailure(res, "token_reduction") {
		t.Fatalf("应命中 token_reduction 检查：%v", res.Errors)
	}
}

func TestValidate_ProtectedFragmentMissingFails(t *testing.T) {
	original := []types.Message{{Role: "user", Content: "调用 chatService.Run 处理 128 条"}}
	optimized := []types.Message{{Role: "user", Content: "处理 128 条"}}
	in := newInput(original, optimized)
	in.Fragments = []types.ProtectedFragment{
		{MessageIndex: 0, Original: "chatService", Type: types.FragmentIdentifier},
		{MessageIndex: 0, Original: "128", Type: types.FragmentNumber},
	}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("保护片段丢失时应验证失败")
	}
	if !hasCheckFailure(res, "protected_fragments") {
		t.Fatalf("应命中 protected_fragments 检查：%v", res.Errors)
	}
}

func TestValidate_AllowedRemovalPasses(t *testing.T) {
	original := []types.Message{{Role: "system", Content: "示例代码已删除"}}
	optimized := []types.Message{{Role: "system", Content: ""}}
	in := Input{
		Original:        original,
		Optimized:       optimized,
		OriginalTokens:  10,
		OptimizedTokens: 5,
		Fragments: []types.ProtectedFragment{
			{MessageIndex: 0, Original: "示例代码", Type: types.FragmentCodeBlock, AllowedRemoval: true},
		},
	}

	// 显式允许删除代码示例时，仅 protected_fragments 检查不因该片段失败；
	// 但 System 消息被清空仍会被其他检查拦截，这里是预期行为。
	res := New(types.DefaultRuleConfig()).Validate(in)
	if hasCheckFailure(res, "protected_fragments") {
		t.Fatalf("AllowedRemoval 片段不应触发零丢失失败：%v", res.Errors)
	}
}

func TestValidate_SystemMissingFails(t *testing.T) {
	original := []types.Message{
		{Role: "system", Content: "你是助手。"},
		{Role: "user", Content: "你好"},
	}
	optimized := []types.Message{{Role: "user", Content: "你好"}}

	res := New(types.DefaultRuleConfig()).Validate(newInput(original, optimized))
	if res.Passed {
		t.Fatal("System 段丢失时应验证失败")
	}
	if !hasCheckFailure(res, "role_integrity") {
		t.Fatalf("应命中 role_integrity 检查：%v", res.Errors)
	}
}

func TestValidate_ToolChangedFails(t *testing.T) {
	msgs := []types.Message{{Role: "user", Content: "你好"}}
	in := newInput(msgs, msgs)
	in.OriginalTools = []json.RawMessage{json.RawMessage(`{"name":"search"}`)}
	in.OptimizedTools = []json.RawMessage{json.RawMessage(`{"name":"other"}`)}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("Tool 定义被修改时应验证失败")
	}
	if !hasCheckFailure(res, "tool_integrity") {
		t.Fatalf("应命中 tool_integrity 检查：%v", res.Errors)
	}
}

func TestValidate_SizeRatioFails(t *testing.T) {
	original := []types.Message{{Role: "user", Content: strings.Repeat("内容", 50)}}
	optimized := []types.Message{{Role: "user", Content: "内容"}}

	in := Input{
		Original:        original,
		Optimized:       optimized,
		OriginalTokens:  100,
		OptimizedTokens: 5,
	}
	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("过度压缩时应验证失败")
	}
	if !hasCheckFailure(res, "size_ratio") {
		t.Fatalf("应命中 size_ratio 检查：%v", res.Errors)
	}
}

func TestValidate_JSONSchemaIntegrity(t *testing.T) {
	msgs := []types.Message{{Role: "user", Content: "你好"}}
	valid := json.RawMessage(`{"type":"function","function":{"name":"search","parameters":{"type":"object","required":["q"],"properties":{"q":{"type":"string"},"tags":{"type":"array","items":{"type":"string"}}}}}}`)

	in := newInput(msgs, msgs)
	in.OriginalTools = []json.RawMessage{valid}
	in.OptimizedTools = []json.RawMessage{valid}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if !res.Passed {
		t.Fatalf("合法 JSON Schema 应通过：%v", res.Errors)
	}
}

func TestValidate_JSONSchemaBrokenFails(t *testing.T) {
	msgs := []types.Message{{Role: "user", Content: "你好"}}
	broken := json.RawMessage(`{"type":"function","function":{"name":"search","parameters":{"type":"object","required":["q"],"properties":{"other":{"type":"string"}}}}}`)

	in := newInput(msgs, msgs)
	in.OriginalTools = []json.RawMessage{broken}
	in.OptimizedTools = []json.RawMessage{broken}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("required 字段未在 properties 中声明时应验证失败")
	}
	if !hasCheckFailure(res, "json_schema_integrity") {
		t.Fatalf("应命中 json_schema_integrity 检查：%v", res.Errors)
	}
}

func TestValidate_RoleAlternationFails(t *testing.T) {
	original := []types.Message{{Role: "user", Content: "第一问"}, {Role: "user", Content: "第二问"}}
	res := New(types.DefaultRuleConfig()).Validate(newInput(original, original))
	if res.Passed {
		t.Fatal("连续 user 消息应验证失败")
	}
	if !hasCheckFailure(res, "role_alternation") {
		t.Fatalf("应命中 role_alternation 检查：%v", res.Errors)
	}
}

func TestValidate_RoleAlternationPasses(t *testing.T) {
	msgs := []types.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "问"},
		{Role: "assistant", Content: "答"},
		{Role: "user", Content: "追问"},
	}
	res := New(types.DefaultRuleConfig()).Validate(newInput(msgs, msgs))
	if !res.Passed {
		t.Fatalf("合法交替对话应通过：%v", res.Errors)
	}
}

func TestValidate_ToolSequencePasses(t *testing.T) {
	msgs := []types.Message{
		{Role: "user", Content: "查天气"},
		{Role: "assistant", Content: "调用工具"},
		{Role: "tool", Content: "晴", ToolCallID: "call_1"},
		{Role: "tool", Content: "25℃", ToolCallID: "call_2"},
		{Role: "assistant", Content: "今天晴，25℃"},
	}
	res := New(types.DefaultRuleConfig()).Validate(newInput(msgs, msgs))
	if !res.Passed {
		t.Fatalf("assistant→tool→assistant 序列应通过：%v", res.Errors)
	}
}

func TestValidate_TokenWindowExceededFails(t *testing.T) {
	msgs := []types.Message{{Role: "user", Content: "你好"}}
	in := newInput(msgs, msgs) // 默认 OptimizedTokens = 90
	in.OptimizedTokens = 700
	in.Target = Target{MaxContextTokens: 1000, ReservedOutputTokens: 100}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("超出目标窗口预算时应验证失败")
	}
	if !hasCheckFailure(res, "token_window") {
		t.Fatalf("应命中 token_window 检查：%v", res.Errors)
	}
}

func TestValidate_TokenWindowPasses(t *testing.T) {
	msgs := []types.Message{{Role: "user", Content: "你好"}}
	in := newInput(msgs, msgs)
	in.Target = Target{MaxContextTokens: 100000, ReservedOutputTokens: 1000}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if !res.Passed {
		t.Fatalf("在窗口预算内应通过：%v", res.Errors)
	}
}

func TestValidate_ClaudeRejectsDeveloper(t *testing.T) {
	msgs := []types.Message{
		{Role: "system", Content: "sys"},
		{Role: "developer", Content: "开发指令"},
		{Role: "user", Content: "hi"},
	}
	in := newInput(msgs, msgs)
	in.Target = Target{Style: "claude"}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("Claude 风格不支持 developer role")
	}
	if !hasCheckFailure(res, "model_specific_fields") {
		t.Fatalf("应命中 model_specific_fields 检查：%v", res.Errors)
	}
}

func TestValidate_ClaudeRejectsMultipleSystem(t *testing.T) {
	msgs := []types.Message{
		{Role: "system", Content: "sys1"},
		{Role: "system", Content: "sys2"},
		{Role: "user", Content: "hi"},
	}
	in := newInput(msgs, msgs)
	in.Target = Target{Style: "claude"}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("Claude 仅允许一条 system 消息")
	}
	if !hasCheckFailure(res, "model_specific_fields") {
		t.Fatalf("应命中 model_specific_fields 检查：%v", res.Errors)
	}
}

func TestValidate_OpenAIRejectsReasoningContent(t *testing.T) {
	msgs := []types.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "ok", ReasoningContent: "思考"},
	}
	in := newInput(msgs, msgs)
	in.Target = Target{Style: "openai"}

	res := New(types.DefaultRuleConfig()).Validate(in)
	if res.Passed {
		t.Fatal("OpenAI 风格不支持 reasoning_content")
	}
	if !hasCheckFailure(res, "model_specific_fields") {
		t.Fatalf("应命中 model_specific_fields 检查：%v", res.Errors)
	}
}

func TestValidate_DeepSeekReasoningOnlyOnAssistant(t *testing.T) {
	valid := []types.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "ok", ReasoningContent: "思考"},
	}
	in := newInput(valid, valid)
	in.Target = Target{Style: "deepseek"}
	if res := New(types.DefaultRuleConfig()).Validate(in); !res.Passed {
		t.Fatalf("DeepSeek assistant 携带 reasoning_content 应通过：%v", res.Errors)
	}

	invalid := []types.Message{
		{Role: "user", Content: "hi", ReasoningContent: "思考"},
		{Role: "assistant", Content: "ok"},
	}
	in = newInput(invalid, invalid)
	in.Target = Target{Style: "deepseek"}
	if res := New(types.DefaultRuleConfig()).Validate(in); res.Passed {
		t.Fatal("reasoning_content 出现在 user 消息应验证失败")
	}
}

func hasCheckFailure(res *types.ValidationResult, name string) bool {
	for _, c := range res.Checks {
		if c.Name == name && !c.Passed {
			return true
		}
	}
	return false
}
