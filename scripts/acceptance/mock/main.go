// Command acceptance-mock 为 V1.0 验收提供可控 OpenAI 兼容模型端点（:9998）。
// 行为由请求 model 名驱动：
//
//	含 "bad"   → 返回非法 JSON（触发质量 STRUCTURE_ERROR）
//	含 "json"  → 返回 {"answer":"42"}
//	其他       → 返回普通文本
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "list",
			"data": []any{
				map[string]any{"id": "acc-text", "object": "model"},
				map[string]any{"id": "acc-json", "object": "model"},
				map[string]any{"id": "acc-bad", "object": "model"},
			},
		})
	})

	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		content := "验收普通回复。"
		lower := strings.ToLower(req.Model)
		if strings.Contains(lower, "bad") {
			content = "{oops 这不是合法 JSON"
		} else if strings.Contains(lower, "json") {
			content = `{"answer":"42"}`
		}

		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			chunk, _ := json.Marshal(map[string]any{
				"id": "cmpl-acc", "object": "chat.completion.chunk", "created": time.Now().Unix(),
				"model": req.Model,
				"choices": []any{map[string]any{
					"index": 0, "delta": map[string]any{"role": "assistant", "content": content},
					"finish_reason": nil,
				}},
			})
			final, _ := json.Marshal(map[string]any{
				"id": "cmpl-acc", "object": "chat.completion.chunk", "created": time.Now().Unix(),
				"model": req.Model,
				"choices": []any{map[string]any{
					"index": 0, "delta": map[string]any{}, "finish_reason": "stop",
				}},
				"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 6, "total_tokens": 16},
			})
			fmt.Fprintf(w, "data: %s\n\n", chunk)
			if flusher != nil {
				flusher.Flush()
			}
			time.Sleep(20 * time.Millisecond)
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", final)
			if flusher != nil {
				flusher.Flush()
			}
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cmpl-acc", "object": "chat.completion", "created": time.Now().Unix(),
			"model": req.Model,
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 6, "total_tokens": 16},
		})
	})

	log.Println("acceptance mock listening on :9998")
	log.Fatal(http.ListenAndServe(":9998", mux))
}
