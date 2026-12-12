package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/gateway/anthropic"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	gwmw "github.com/modelflow/modelflow/internal/gateway/middleware"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// AnthropicHandler handles POST /v1/messages (Anthropic Messages API compatible).
// It reuses the same ChatService as /v1/chat/completions; no routing, quota,
// audit or failover logic is duplicated.
type AnthropicHandler struct {
	svc gwife.ChatService
}

// NewAnthropicHandler creates a handler backed by the given ChatService.
func NewAnthropicHandler(svc gwife.ChatService) *AnthropicHandler {
	return &AnthropicHandler{svc: svc}
}

func writeAnthropic(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeAnthropicError(w http.ResponseWriter, status int, errType, message string) {
	var body anthropic.ErrorResponse
	body.Type = "error"
	body.Error.Type = errType
	body.Error.Message = message
	writeAnthropic(w, status, body)
}

// writeAnthropicAppError maps an AppError to an Anthropic error envelope.
func writeAnthropicAppError(w http.ResponseWriter, err error) {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		status := appErr.HTTPStatus()
		kind := "api_error"
		switch {
		case status == http.StatusUnauthorized:
			kind = "authentication_error"
		case status == http.StatusForbidden || status == http.StatusTooManyRequests:
			kind = "permission_error"
		case status >= 400 && status < 500:
			kind = "invalid_request_error"
		}
		writeAnthropicError(w, status, kind, safePublicMessage(err))
		return
	}
	writeAnthropicError(w, http.StatusInternalServerError, "api_error", "internal server error")
}

// Messages handles POST /v1/messages.
func (h *AnthropicHandler) Messages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req anthropic.Request
	if err := gwmw.DecodeJSON(r, &req); err != nil {
		// Status-aware: oversized chunked bodies surface as 413, not 400 (M-5).
		writeAnthropicAppError(w, err)
		return
	}
	chatReq, err := anthropic.ToChatRequest(req)
	if err != nil {
		writeAnthropicError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	chatReq.TenantID = gwmw.TenantIDFromContext(ctx)
	chatReq.APIKeyID = gwmw.APIKeyIDFromContext(ctx)
	chatReq.RequestID = gwmw.RequestIDFromContext(ctx)

	slog.Info("anthropic messages request",
		"request_id", chatReq.RequestID,
		"model", chatReq.Model,
		"stream", chatReq.Stream,
		"messages_count", len(chatReq.Messages),
		"tenant_id", chatReq.TenantID,
	)

	if chatReq.Stream {
		// Anthropic 协议规定 message_delta.usage 始终存在，强制让应用层
		// 发出独立 usage 帧，避免计数恒为 0。该标志只作用于流式输出，
		// 不影响记账（recordUsage 一直按真实 token 统计）。
		chatReq.StreamOptions = &gwife.StreamOptions{IncludeUsage: true}
		h.streamMessages(w, r, chatReq)
		return
	}
	resp, err := h.svc.ChatCompletion(ctx, *chatReq)
	if err != nil {
		slog.Error("anthropic messages failed", "request_id", chatReq.RequestID, "error", err)
		writeAnthropicAppError(w, err)
		return
	}
	writeAnthropic(w, http.StatusOK, anthropic.ToResponse(resp))
}

func (h *AnthropicHandler) streamMessages(w http.ResponseWriter, r *http.Request, req *gwife.ChatRequest) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeAnthropicError(w, http.StatusInternalServerError, "api_error", "streaming not supported")
		return
	}

	msgID := "msg_" + strings.TrimPrefix(completionID(req.RequestID), "chatcmpl-")
	if msgID == "msg_" {
		msgID = "msg_" + fmt.Sprintf("%d", time.Now().UnixNano())
	}
	// message_start: the message object with empty content and zero output tokens.
	start := anthropic.Response{
		ID: msgID, Type: "message", Role: "assistant", Model: req.Model,
		Content: []anthropic.ContentBlock{}, StopReason: "", StopSequence: nil,
		Usage: anthropic.Usage{},
	}
	writeAnthropicSSE(w, flusher, "message_start", anthropic.MessageStartEvent{Type: "message_start", Message: start})

	chunkCh := make(chan *gwife.ChatChunk, 8)
	errCh := make(chan error, 1)
	go func() {
		if err := h.svc.ChatCompletionStream(r.Context(), *req, chunkCh); err != nil {
			errCh <- err
		}
	}()

	const textIndex = 0
	textStarted := false
	inputTokens := 0
	outputTokens := 0
	stopReason := "end_turn"

	closeText := func() {
		if textStarted {
			writeAnthropicSSE(w, flusher, "content_block_stop", anthropic.ContentBlockStopEvent{Type: "content_block_stop", Index: textIndex})
			textStarted = false
		}
	}

	for {
		select {
		case chunk, ok := <-chunkCh:
			if !ok {
				closeText()
				writeAnthropicSSE(w, flusher, "message_delta", anthropic.MessageDeltaEvent{
					Type:  "message_delta",
					Delta: anthropic.MessageDeltaDelta{StopReason: stopReason, StopSequence: nil},
					Usage: anthropic.Usage{InputTokens: inputTokens, OutputTokens: outputTokens},
				})
				writeAnthropicSSE(w, flusher, "message_stop", anthropic.MessageStopEvent{Type: "message_stop"})
				slog.Info("anthropic streaming completed", "request_id", req.RequestID)
				return
			}
			if chunk == nil {
				continue
			}
			// OpenAI include_usage 帧的 choices 为空，但携带真实 token 计数；
			// Anthropic 协议把它放在 message_delta.usage，必须在这里采集。
			if chunk.Usage != nil {
				inputTokens = chunk.Usage.PromptTokens
				outputTokens = chunk.Usage.CompletionTokens
			}
			if len(chunk.Choices) == 0 {
				continue
			}
			choice := chunk.Choices[0]
			if choice.FinishReason != "" {
				stopReason = mapStreamFinishReason(choice.FinishReason)
			}
			delta := choice.Delta.Content
			if delta == "" {
				continue
			}
			if !textStarted {
				writeAnthropicSSE(w, flusher, "content_block_start", anthropic.ContentBlockStartEvent{
					Type: "content_block_start", Index: textIndex,
					ContentBlock: anthropic.ContentBlock{Type: "text", Text: ""},
				})
				textStarted = true
			}
			writeAnthropicSSE(w, flusher, "content_block_delta", anthropic.ContentBlockDeltaEvent{
				Type: "content_block_delta", Index: textIndex,
				Delta: anthropic.TextDelta{Type: "text_delta", Text: delta},
			})
		case err := <-errCh:
			slog.Error("anthropic stream error", "request_id", req.RequestID, "error", err)
			closeText()
			writeAnthropicSSE(w, flusher, "error", map[string]any{
				"type": "error",
				"error": map[string]any{
					"type":    errorCodeOf(err),
					"message": safePublicMessage(err),
				},
			})
			return
		case <-r.Context().Done():
			slog.Info("anthropic streaming client disconnected", "request_id", req.RequestID)
			return
		}
	}
}

// completionID derives a stable id from the request id (shared logic with the
// OpenAI handler, duplicated here to avoid coupling handlers).
func completionID(requestID string) string {
	id := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return -1
	}, requestID)
	if len(id) > 24 {
		id = id[:24]
	}
	if id == "" {
		id = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return "chatcmpl-" + id
}

func mapStreamFinishReason(reason string) string {
	switch strings.ToLower(reason) {
	case "length":
		return "max_tokens"
	case "tool_calls":
		return "tool_use"
	default:
		return "end_turn"
	}
}

func writeAnthropicSSE(w http.ResponseWriter, flusher http.Flusher, event string, data any) {
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
	flusher.Flush()
}
