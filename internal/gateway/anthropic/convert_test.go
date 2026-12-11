package anthropic

import (
	"encoding/json"
	"testing"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
)

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestToChatRequestBasic(t *testing.T) {
	req := Request{
		Model:     "auto",
		System:    raw(`"You are helpful."`),
		Messages:  []Message{{Role: "user", Content: raw(`"hello"`)}},
		MaxTokens: 100,
	}
	got, err := ToChatRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 2 || got.Messages[0].Role != "system" || got.Messages[0].Content != "You are helpful." {
		t.Fatalf("system not prepended: %+v", got.Messages)
	}
	if got.Messages[1].Content != "hello" || got.MaxTokens == nil || *got.MaxTokens != 100 {
		t.Fatalf("bad conversion: %+v", got)
	}
}

func TestToChatRequestContentBlocks(t *testing.T) {
	content := raw(`[
		{"type":"text","text":"look at this"},
		{"type":"image","source":{"type":"base64","media_type":"image/png","data":"abc"}},
		{"type":"tool_use","id":"tu1","name":"get_weather","input":{"city":"Paris"}},
		{"type":"tool_result","tool_use_id":"tu1","content":"sunny","is_error":false}
	]`)
	req := Request{
		Model: "auto", Messages: []Message{{Role: "user", Content: content}}, MaxTokens: 50,
	}
	got, err := ToChatRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	text := got.Messages[0].Content
	for _, want := range []string{"look at this", "image", "tool_use id=tu1", "get_weather", `"city":"Paris"`, "tool_result tool_use_id=tu1", "sunny"} {
		if !contains(text, want) {
			t.Errorf("rendered text missing %q: %s", want, text)
		}
	}
}

func TestToChatRequestSystemBlocks(t *testing.T) {
	req := Request{
		Model: "auto",
		System: raw(`[{"type":"text","text":"first"},{"type":"text","text":"second"}]`),
		Messages: []Message{{Role: "user", Content: raw(`"hi"`)}}, MaxTokens: 10,
	}
	got, err := ToChatRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages[0].Content != "first\nsecond" {
		t.Fatalf("system blocks not joined: %q", got.Messages[0].Content)
	}
}

func TestToChatRequestToolsAndToolChoice(t *testing.T) {
	req := Request{
		Model:    "auto",
		Messages: []Message{{Role: "user", Content: raw(`"weather?"`)}}, MaxTokens: 10,
		Tools: []Tool{{Name: "get_weather", Description: "Get weather", InputSchema: raw(`{"type":"object","properties":{"city":{"type":"string"}}}`)}},
		ToolChoice: raw(`{"type":"tool","name":"get_weather"}`),
	}
	got, err := ToChatRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tools) != 1 || got.Tools[0].Type != "function" || got.Tools[0].Function.Name != "get_weather" {
		t.Fatalf("tool not converted: %+v", got.Tools)
	}
	choice, ok := got.ToolChoice.(map[string]any)
	if !ok || choice["type"] != "function" {
		t.Fatalf("tool_choice not converted: %v", got.ToolChoice)
	}
}

func TestToChatRequestValidation(t *testing.T) {
	cases := []struct {
		name string
		req  Request
	}{
		{"missing model", Request{Messages: []Message{{Role: "user", Content: raw(`"hi"`)}}, MaxTokens: 10}},
		{"missing max_tokens", Request{Model: "auto", Messages: []Message{{Role: "user", Content: raw(`"hi"`)}}}},
		{"bad role", Request{Model: "auto", Messages: []Message{{Role: "system", Content: raw(`"hi"`)}}, MaxTokens: 10}},
		{"empty content", Request{Model: "auto", Messages: []Message{{Role: "user", Content: raw(`""`)}}, MaxTokens: 10}},
	}
	for _, c := range cases {
		if _, err := ToChatRequest(c.req); err == nil {
			t.Errorf("%s: expected error", c.name)
		}
	}
}

func TestToResponse(t *testing.T) {
	resp := &gwife.ChatResponse{
		ID: "chatcmpl-1", Model: "qwen3.5:9b",
		Choices: []gwife.Choice{{Message: gwife.Message{Role: "assistant", Content: "hello"}, FinishReason: "length"}},
		Usage:   gwife.Usage{PromptTokens: 5, CompletionTokens: 7, TotalTokens: 12},
	}
	got := ToResponse(resp)
	if got.Type != "message" || got.Role != "assistant" || got.ID != "chatcmpl-1" {
		t.Fatalf("bad envelope: %+v", got)
	}
	if len(got.Content) != 1 || got.Content[0].Text != "hello" {
		t.Fatalf("bad content: %+v", got.Content)
	}
	if got.StopReason != "max_tokens" {
		t.Fatalf("stop reason: %s", got.StopReason)
	}
	if got.Usage.InputTokens != 5 || got.Usage.OutputTokens != 7 {
		t.Fatalf("bad usage: %+v", got.Usage)
	}
}

func TestMapFinishReason(t *testing.T) {
	cases := map[string]string{
		"stop": "end_turn", "length": "max_tokens", "tool_calls": "tool_use", "": "end_turn",
	}
	for in, want := range cases {
		if got := mapFinishReason(in); got != want {
			t.Errorf("mapFinishReason(%q)=%q want %q", in, got, want)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
