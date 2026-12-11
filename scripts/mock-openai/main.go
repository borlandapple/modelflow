// Command mock-openai 提供本地 OpenAI 兼容 mock 服务（端口 9999），
// 供开发/冒烟测试使用：GET /v1/models、POST /v1/chat/completions（支持 SSE 流式）。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"data": []any{
				map[string]any{"id": "mock-chat", "object": "model", "owned_by": "modelflow"},
				map[string]any{"id": "mock-cheap", "object": "model", "owned_by": "modelflow"},
			},
		})
	})

	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			for _, word := range []string{"你好", "，", "这是", "mock", "流式", "回复。"} {
				chunk, _ := json.Marshal(map[string]any{
					"id": "chatcmpl-mock", "object": "chat.completion.chunk", "created": time.Now().Unix(),
					"model": req.Model,
					"choices": []any{map[string]any{
						"index": 0, "delta": map[string]any{"content": word}, "finish_reason": nil,
					}},
				})
				fmt.Fprintf(w, "data: %s\n\n", chunk)
				if flusher != nil {
					flusher.Flush()
				}
				time.Sleep(30 * time.Millisecond)
			}
			final, _ := json.Marshal(map[string]any{
				"id": "chatcmpl-mock", "object": "chat.completion.chunk", "created": time.Now().Unix(),
				"model": req.Model,
				"choices": []any{map[string]any{
					"index": 0, "delta": map[string]any{}, "finish_reason": "stop",
				}},
				"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 6, "total_tokens": 16},
			})
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", final)
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chatcmpl-mock", "object": "chat.completion", "created": time.Now().Unix(),
			"model": req.Model,
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": "你好，这是 mock 非流式回复。"},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 6, "total_tokens": 16},
		})
	})

	log.Println("mock-openai listening on :9999")
	log.Fatal(http.ListenAndServe(":9999", mux))
}
