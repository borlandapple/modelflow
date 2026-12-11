// Package service provides the Gateway business logic layer.
//
// ChatService 在这里是 DEV-ONLY 演示回退实现（返回合成响应），仅用于网关单独测试/演示。
// 生产入口 cmd/api 注入的是 internal/app.ChatService（真实 Provider/Router 链路），
// 本实现不可达。保留仅为兼容未注入依赖的构造路径与单测。
package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/modelflow/modelflow/internal/gateway/interface"
)

// ChatService 是 DEV-ONLY 合成响应实现，供 Gateway 脱离 Provider/Router 单独测试。
// 生产路径由 cmd/api 注入 internal/app.ChatService，本类型不会被使用。
type ChatService struct {
	mu sync.Mutex
}

// NewChatService creates a new mock ChatService.
func NewChatService() *ChatService {
	return &ChatService{}
}

// ChatCompletion returns a synthetic chat completion response.
func (s *ChatService) ChatCompletion(ctx context.Context, req iface.ChatRequest) (*iface.ChatResponse, error) {
	// Simulate a small delay
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(100 * time.Millisecond):
	}

	lastMsg := lastUserMessage(req.Messages)
	reply := fmt.Sprintf("Hello! I'm the ModelFlow AI Gateway demo. You said: %s\n\n(This is a mock response — real Provider integration comes in Phase 02)", truncate(lastMsg, 200))

	return &iface.ChatResponse{
		ID:      "chatcmpl-" + req.RequestID[:8],
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   req.Model,
		Choices: []iface.Choice{
			{
				Index: 0,
				Message: iface.Message{
					Role:    "assistant",
					Content: reply,
				},
				FinishReason: "stop",
			},
		},
		Usage: iface.Usage{
			PromptTokens:     estimateTokens(totalMessageText(req.Messages)),
			CompletionTokens: estimateTokens(reply),
			TotalTokens:      estimateTokens(totalMessageText(req.Messages)) + estimateTokens(reply),
		},
	}, nil
}

// ChatCompletionStream sends a synthetic streaming response through the channel.
func (s *ChatService) ChatCompletionStream(ctx context.Context, req iface.ChatRequest, chunkCh chan<- *iface.ChatChunk) error {
	defer close(chunkCh)

	reply := fmt.Sprintf("Hello! I'm the ModelFlow AI Gateway demo streaming response.\n\n(Real streaming Provider integration comes in Phase 02)")

	// Split into simulated chunks (word by word)
	words := strings.Split(reply, " ")
	now := time.Now().Unix()

	for i, word := range words {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case chunkCh <- &iface.ChatChunk{
			ID:      "chatcmpl-" + req.RequestID[:8],
			Object:  "chat.completion.chunk",
			Created: now,
			Model:   req.Model,
			Choices: []iface.ChunkChoice{
				{
					Index: 0,
					Delta: iface.Message{
						Role:    "assistant",
						Content: word + " ",
					},
					FinishReason: "",
				},
			},
		}:
			// Simulate streaming delay
			time.Sleep(30 * time.Millisecond)
		}
		if i == len(words)-1 {
			// Final chunk with finish_reason
			select {
			case <-ctx.Done():
				return ctx.Err()
			case chunkCh <- &iface.ChatChunk{
				ID:      "chatcmpl-" + req.RequestID[:8],
				Object:  "chat.completion.chunk",
				Created: now,
				Model:   req.Model,
				Choices: []iface.ChunkChoice{
					{
						Index:        0,
						Delta:        iface.Message{},
						FinishReason: "stop",
					},
				},
			}:
			}
		}
	}
	if req.StreamOptions != nil && req.StreamOptions.IncludeUsage {
		in := estimateTokens(totalMessageText(req.Messages))
		out := estimateTokens(reply)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case chunkCh <- &iface.ChatChunk{
			ID:      "chatcmpl-" + req.RequestID[:8],
			Object:  "chat.completion.chunk",
			Created: now,
			Model:   req.Model,
			Choices: []iface.ChunkChoice{},
			Usage: &iface.Usage{
				PromptTokens:     in,
				CompletionTokens: out,
				TotalTokens:      in + out,
			},
		}:
		}
	}
	return nil
}

// --- helpers ---

func lastUserMessage(messages []iface.Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			return messages[i].Content
		}
	}
	return ""
}

func totalMessageText(messages []iface.Message) string {
	var sb strings.Builder
	for _, m := range messages {
		sb.WriteString(m.Content)
		sb.WriteString(" ")
	}
	return sb.String()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// Simple heuristic: ~4 chars per token (English), ~2 chars (Chinese)
func estimateTokens(text string) int {
	if text == "" {
		return 0
	}
	return len(text) / 4
}
