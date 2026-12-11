package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
)

// OpenAI SSE：usage 帧在 [DONE] 之前，choices 为空数组，且普通内容帧不带 usage 字段。
func TestOpenAIStreamUsageBeforeDone(t *testing.T) {
	svc := &fakeChatSvc{chunks: []*gwife.ChatChunk{
		{Choices: []gwife.ChunkChoice{{Delta: gwife.Message{Content: "hi"}}}},
		{Choices: []gwife.ChunkChoice{}, Usage: &gwife.Usage{
			PromptTokens: 9, CompletionTokens: 3, TotalTokens: 12,
		}},
	}}
	h := NewChatHandler(svc)
	body := `{"model":"m1","messages":[{"role":"user","content":"hi"}],"stream":true,"stream_options":{"include_usage":true}}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ChatCompletion(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	out := w.Body.String()
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type=%s", ct)
	}
	usageIdx := strings.Index(out, `"usage":{"prompt_tokens":9`)
	doneIdx := strings.Index(out, "data: [DONE]")
	contentIdx := strings.Index(out, `"content":"hi"`)
	if usageIdx < 0 || doneIdx < 0 || contentIdx < 0 {
		t.Fatalf("missing frame(s): %s", out)
	}
	if !(contentIdx < usageIdx && usageIdx < doneIdx) {
		t.Fatalf("wrong frame order: content=%d usage=%d done=%d", contentIdx, usageIdx, doneIdx)
	}
	if !strings.Contains(out, `"choices":[]`) {
		t.Fatalf("usage frame choices not empty array: %s", out)
	}
}

// 未开启 include_usage 时，SSE 中不应出现 usage 字段。
func TestOpenAIStreamNoUsageByDefault(t *testing.T) {
	svc := &fakeChatSvc{chunks: []*gwife.ChatChunk{
		{Choices: []gwife.ChunkChoice{{Delta: gwife.Message{Content: "hi"}}}},
	}}
	h := NewChatHandler(svc)
	body := `{"model":"m1","messages":[{"role":"user","content":"hi"}],"stream":true}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ChatCompletion(w, req)
	if strings.Contains(w.Body.String(), `"usage"`) {
		t.Fatalf("unexpected usage field: %s", w.Body.String())
	}
}
