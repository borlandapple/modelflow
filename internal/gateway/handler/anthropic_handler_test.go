package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
)

type fakeChatSvc struct {
	resp   *gwife.ChatResponse
	chunks []*gwife.ChatChunk
}

func (f *fakeChatSvc) ChatCompletion(_ context.Context, _ gwife.ChatRequest) (*gwife.ChatResponse, error) {
	return f.resp, nil
}

func (f *fakeChatSvc) ChatCompletionStream(_ context.Context, _ gwife.ChatRequest, ch chan<- *gwife.ChatChunk) error {
	for _, c := range f.chunks {
		ch <- c
	}
	close(ch)
	return nil
}

func TestAnthropicMessagesNonStream(t *testing.T) {
	svc := &fakeChatSvc{resp: &gwife.ChatResponse{
		ID: "chatcmpl-abc", Model: "qwen3.5:9b",
		Choices: []gwife.Choice{{Message: gwife.Message{Role: "assistant", Content: "hello"}, FinishReason: "stop"}},
		Usage:   gwife.Usage{PromptTokens: 3, CompletionTokens: 4, TotalTokens: 7},
	}}
	h := NewAnthropicHandler(svc)
	body := `{"model":"auto","messages":[{"role":"user","content":"hi"}],"max_tokens":10}`
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Messages(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var got struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Role    string `json:"role"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Usage      struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != "message" || got.Role != "assistant" || got.ID != "chatcmpl-abc" {
		t.Fatalf("bad envelope: %+v", got)
	}
	if len(got.Content) != 1 || got.Content[0].Text != "hello" {
		t.Fatalf("bad content: %+v", got.Content)
	}
	if got.StopReason != "end_turn" || got.Usage.InputTokens != 3 || got.Usage.OutputTokens != 4 {
		t.Fatalf("bad stop/usage: %+v", got)
	}
}

func TestAnthropicMessagesValidation(t *testing.T) {
	h := NewAnthropicHandler(&fakeChatSvc{})
	body := `{"model":"auto","messages":[{"role":"user","content":"hi"}]}` // no max_tokens
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Messages(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Type  string                         `json:"type"`
		Error struct{ Type, Message string } `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != "error" || got.Error.Type != "invalid_request_error" {
		t.Fatalf("bad error envelope: %+v", got)
	}
}

func TestAnthropicMessagesStream(t *testing.T) {
	svc := &fakeChatSvc{chunks: []*gwife.ChatChunk{
		{Choices: []gwife.ChunkChoice{{Delta: gwife.Message{Content: "hel"}, FinishReason: ""}}},
		{Choices: []gwife.ChunkChoice{{Delta: gwife.Message{Content: "lo"}, FinishReason: "stop"}}},
		{Choices: []gwife.ChunkChoice{}, Usage: &gwife.Usage{PromptTokens: 11, CompletionTokens: 5, TotalTokens: 16}},
	}}
	h := NewAnthropicHandler(svc)
	body := `{"model":"auto","messages":[{"role":"user","content":"hi"}],"max_tokens":10,"stream":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Messages(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type=%s", ct)
	}
	var events []string
	scanner := bufio.NewScanner(strings.NewReader(w.Body.String()))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			events = append(events, strings.TrimPrefix(line, "event: "))
		}
	}
	want := []string{"message_start", "content_block_start", "content_block_delta", "content_block_delta", "content_block_stop", "message_delta", "message_stop"}
	if len(events) != len(want) {
		t.Fatalf("events=%v want=%v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events=%v want=%v", events, want)
		}
	}
	if !strings.Contains(w.Body.String(), `"text":"hel"`) || !strings.Contains(w.Body.String(), `"text":"lo"`) {
		t.Fatalf("missing text deltas: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"input_tokens":11`) || !strings.Contains(w.Body.String(), `"output_tokens":5`) {
		t.Fatalf("message_delta usage not propagated: %s", w.Body.String())
	}
}
