package adapter

import (
	"encoding/json"
	"strings"
	"testing"

	prompttypes "github.com/modelflow/modelflow/internal/prompt/types"
)

func TestDetectStyle(t *testing.T) {
	cases := []struct {
		provider string
		model    string
		want     ModelStyle
	}{
		{"openai", "gpt-4o", StyleOpenAI},
		{"anthropic", "claude-3-5-sonnet", StyleClaude},
		{"", "claude-3-opus", StyleClaude},
		{"ollama", "qwen2.5:7b", StyleOllama},
		{"deepseek", "deepseek-chat", StyleDeepSeek},
		{"", "deepseek-reasoner", StyleDeepSeek},
		{"azure", "gpt-4o", StyleOpenAI},
	}
	for _, tc := range cases {
		if got := DetectStyle(tc.provider, tc.model); got != tc.want {
			t.Fatalf("DetectStyle(%q,%q)=%q，期望 %q", tc.provider, tc.model, got, tc.want)
		}
	}
}

func TestDetectOllamaTemplate(t *testing.T) {
	if got := DetectOllamaTemplate("llama3.1:8b"); got != OllamaTemplateLlama3 {
		t.Fatalf("llama 应使用 llama3 模板，实际 %q", got)
	}
	if got := DetectOllamaTemplate("qwen2.5:7b"); got != OllamaTemplateQwen2 {
		t.Fatalf("qwen 应使用 qwen2 模板，实际 %q", got)
	}
	if got := DetectOllamaTemplate("mistral"); got != OllamaTemplateChatML {
		t.Fatalf("其他模型应回退 chatml，实际 %q", got)
	}
}

func TestRender_OpenAIKeepsMessages(t *testing.T) {
	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "system", Content: "sys"},
			{Role: "user", Content: "hi"},
		},
		Tools:      []json.RawMessage{json.RawMessage(`{"type":"function","function":{"name":"search"}}`)},
		ToolChoice: json.RawMessage(`"auto"`),
	}
	out := Render(req, StyleOptions{Style: StyleOpenAI})

	if out.System != "" || out.Prompt != "" {
		t.Fatalf("OpenAI 风格不应使用 System/Prompt 字段")
	}
	if len(out.Messages) != 2 || out.Messages[1].Content != "hi" {
		t.Fatalf("消息应保持原样：%+v", out.Messages)
	}
	if len(out.Tools) != 1 || string(out.ToolChoice) != `"auto"` {
		t.Fatalf("tools/tool_choice 应原样透传")
	}
}

func TestRender_ClaudeSystemAndTurns(t *testing.T) {
	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "system", Content: "你是 <助手> & 朋友"},
			{Role: "user", Content: "第一问"},
			{Role: "assistant", Content: "第一答"},
			{Role: "user", Content: "第二问"},
		},
	}
	out := Render(req, StyleOptions{Style: StyleClaude})

	if !strings.Contains(out.System, "<system>") || !strings.Contains(out.System, "&lt;助手&gt; &amp; 朋友") {
		t.Fatalf("System 应为转义后的 XML：%q", out.System)
	}
	for _, want := range []string{"\n\nHuman: 第一问", "\n\nAssistant: 第一答", "\n\nHuman: 第二问"} {
		if !strings.Contains(out.Prompt, want) {
			t.Fatalf("Claude Prompt 缺少 %q：%q", want, out.Prompt)
		}
	}
	if !strings.HasSuffix(out.Prompt, "\n\nAssistant:") {
		t.Fatalf("Claude Prompt 应以 Assistant: 结尾：%q", out.Prompt)
	}
	if len(out.Messages) != 0 {
		t.Fatalf("Claude 风格使用 Prompt 文本，不应输出 Messages")
	}
}

func TestRender_ClaudeMergesConsecutiveUser(t *testing.T) {
	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "user", Content: "第一段"},
			{Role: "user", Content: "第二段"},
		},
	}
	out := Render(req, StyleOptions{Style: StyleClaude})
	if strings.Count(out.Prompt, "Human:") != 1 {
		t.Fatalf("连续 user 应合并为一轮：%q", out.Prompt)
	}
	if !strings.Contains(out.Prompt, "第一段\n\n第二段") {
		t.Fatalf("合并时应保留两段内容：%q", out.Prompt)
	}
	if len(out.Warnings) == 0 {
		t.Fatal("合并连续同角色消息应给出警告")
	}
}

func TestRender_OllamaLlama3(t *testing.T) {
	req := &prompttypes.PromptRequest{
		ModelID: "llama3.1:8b",
		Messages: []prompttypes.Message{
			{Role: "system", Content: "sys"},
			{Role: "user", Content: "hi"},
		},
	}
	out := Render(req, StyleOptions{Style: StyleOllama})
	if out.Template != OllamaTemplateLlama3 {
		t.Fatalf("应自动选择 llama3 模板，实际 %q", out.Template)
	}
	for _, want := range []string{
		"<|start_header_id|>system<|end_header_id|>\n\nsys<|eot_id|>",
		"<|start_header_id|>user<|end_header_id|>\n\nhi<|eot_id|>",
	} {
		if !strings.Contains(out.Prompt, want) {
			t.Fatalf("llama3 Prompt 缺少 %q：%q", want, out.Prompt)
		}
	}
	if !strings.HasSuffix(out.Prompt, "<|start_header_id|>assistant<|end_header_id|>\n\n") {
		t.Fatalf("llama3 应以 assistant 头结尾：%q", out.Prompt)
	}
}

func TestRender_OllamaChatML(t *testing.T) {
	req := &prompttypes.PromptRequest{
		ModelID: "qwen2.5:7b",
		Messages: []prompttypes.Message{
			{Role: "user", Content: "hi"},
		},
	}
	out := Render(req, StyleOptions{Style: StyleOllama, OllamaTemplate: OllamaTemplateChatML})
	if !strings.Contains(out.Prompt, "<|im_start|>user\nhi<|im_end|>\n") {
		t.Fatalf("chatml Prompt 不正确：%q", out.Prompt)
	}
	if !strings.HasSuffix(out.Prompt, "<|im_start|>assistant\n") {
		t.Fatalf("chatml 应以 assistant 头结尾：%q", out.Prompt)
	}
}

func TestRender_DeepSeekReasoning(t *testing.T) {
	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "user", Content: "问题"},
			{Role: "assistant", Content: "答案", ReasoningContent: "推理过程"},
		},
	}
	out := Render(req, StyleOptions{Style: StyleDeepSeek})
	if len(out.Messages) != 2 {
		t.Fatalf("DeepSeek 应输出消息数组")
	}
	if out.Messages[1].ReasoningContent != "推理过程" {
		t.Fatalf("reasoning_content 应保留：%+v", out.Messages[1])
	}

	// OpenAI 风格不携带 reasoning_content
	openaiOut := Render(req, StyleOptions{Style: StyleOpenAI})
	if openaiOut.Messages[1].ReasoningContent != "" {
		t.Fatalf("OpenAI 风格不应输出 reasoning_content")
	}
}

func TestRender_DoesNotMutateRequest(t *testing.T) {
	req := &prompttypes.PromptRequest{
		ModelID: "claude-3-5-sonnet",
		Messages: []prompttypes.Message{
			{Role: "system", Content: "原始 system"},
			{Role: "user", Content: "原始问题"},
		},
	}
	Render(req, StyleOptions{Style: StyleClaude})
	if req.Messages[0].Content != "原始 system" || req.Messages[1].Content != "原始问题" {
		t.Fatalf("Render 不应修改原始请求：%+v", req.Messages)
	}
}

func TestTransformer_FillsRenderedStyle(t *testing.T) {
	tr := NewTransformer(OpenAICapabilities(), DefaultAdaptationOptions(), nil)
	req := &prompttypes.PromptRequest{
		ProviderType: "anthropic",
		ModelID:      "claude-3-5-sonnet",
		Messages: []prompttypes.Message{
			{Role: "system", Content: "sys"},
			{Role: "user", Content: "hi"},
		},
	}
	res := tr.Transform(req, Capabilities{})
	if res.Rendered == nil {
		t.Fatal("适配结果应包含渲染后的请求")
	}
	if res.Rendered.Style != StyleClaude {
		t.Fatalf("应按 Provider 自动选择 Claude 风格，实际 %q", res.Rendered.Style)
	}
	if !strings.Contains(res.Rendered.Prompt, "\n\nHuman: hi") {
		t.Fatalf("Claude 渲染结果不正确：%q", res.Rendered.Prompt)
	}
}
