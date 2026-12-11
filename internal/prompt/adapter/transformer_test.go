package adapter

import (
	"encoding/json"
	"testing"

	prompttypes "github.com/modelflow/modelflow/internal/prompt/types"
)

func TestTransformer_Safe_OpenAICompatible(t *testing.T) {
	caps := OpenAICapabilities()
	opt := DefaultAdaptationOptions()
	tr := NewTransformer(caps, opt, nil)

	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "system", Content: "你是助手。\n\n\n"},
			{Role: "user", Content: "hello   world\n\n\nok"},
		},
	}
	res := tr.Transform(req, Capabilities{})

	if res.Status != StatusAdapted {
		t.Fatalf("有空白应 adapted，实际 %q", res.Status)
	}
	if res.InputTokensBefore <= 0 || res.InputTokensAfter <= 0 {
		t.Fatalf("Token 估算应为正数，before=%d after=%d", res.InputTokensBefore, res.InputTokensAfter)
	}
}

func TestTransformer_Safe_NoOp(t *testing.T) {
	caps := OpenAICapabilities()
	tr := NewTransformer(caps, DefaultAdaptationOptions(), nil)

	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "system", Content: "clean"},
			{Role: "user", Content: "hello world"},
		},
	}
	res := tr.Transform(req, Capabilities{})

	if res.Status != StatusUnchanged {
		t.Fatalf("无空白应 unchanged，实际 %q", res.Status)
	}
}

func TestTransformer_RejectUnsupportedDeveloperRole(t *testing.T) {
	// 目标模型（Ollama）不支持 developer role
	caps := OllamaCapabilities()
	opt := DefaultAdaptationOptions() // StrictMode=true
	tr := NewTransformer(caps, opt, nil)

	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "system", Content: "sys"},
			{Role: "developer", Content: "开发指令"},
			{Role: "user", Content: "hello"},
		},
	}
	res := tr.Transform(req, Capabilities{})

	if res.Status != StatusRejected {
		t.Fatalf("StrictMode 下不支持的 developer role 应 rejected，实际 %q", res.Status)
	}
	if res.RejectReason == "" {
		t.Fatalf("应给出 rejected 原因")
	}
}

func TestTransformer_DegradeInNonStrictMode(t *testing.T) {
	caps := OllamaCapabilities()
	opt := DefaultAdaptationOptions()
	opt.StrictMode = false
	tr := NewTransformer(caps, opt, nil)

	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{
			{Role: "system", Content: "sys"},
			{Role: "developer", Content: "开发指令"},
			{Role: "user", Content: "hello"},
		},
	}
	res := tr.Transform(req, Capabilities{})

	if res.Status != StatusDegraded {
		t.Fatalf("非 StrictMode 下不兼容应 degraded，实际 %q", res.Status)
	}
}

func TestTransformer_RejectToolCallingUnsupported(t *testing.T) {
	caps := OllamaCapabilities() // Ollama 支持 Tool Calling
	opt := DefaultAdaptationOptions()
	tr := NewTransformer(caps, opt, nil)

	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{{Role: "user", Content: "hi"}},
		Tools:    []json.RawMessage{json.RawMessage(`{"type":"function","function":{"name":"search"}}`)},
	}
	res := tr.Transform(req, Capabilities{})

	// Ollama 支持 Tool Calling，应通过
	if res.Status == StatusRejected {
		t.Fatalf("目标模型支持 Tool Calling 不应 rejected")
	}
}

func TestTransformer_PreservesOriginal(t *testing.T) {
	caps := OpenAICapabilities()
	tr := NewTransformer(caps, DefaultAdaptationOptions(), nil)

	originalContent := "hello   world\n\n\nok"
	req := &prompttypes.PromptRequest{
		Messages: []prompttypes.Message{{Role: "user", Content: originalContent}},
	}
	tr.Transform(req, Capabilities{})

	// 原始 Request 指针的 Content 不应被修改
	if req.Messages[0].Content != originalContent {
		t.Fatalf("适配器不应修改原始请求：%q → %q", originalContent, req.Messages[0].Content)
	}
}

func TestDefaultResolver(t *testing.T) {
	r := NewDefaultResolver()

	if c, ok := r.Resolve("openai", "gpt-4o"); !ok || !c.ToolCalling {
		t.Fatalf("openai 应返回 openai 能力集")
	}
	if _, ok := r.Resolve("ollama", "qwen2.5"); !ok {
		t.Fatalf("ollama 应返回能力集")
	}
	if _, ok := r.Resolve("unknown-provider", "x"); ok {
		t.Fatalf("未知 provider 应返回 false")
	}
}
