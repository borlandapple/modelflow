// Package anthropic implements the Anthropic Messages API compatibility layer.
// It translates Anthropic-shaped requests/responses to and from the internal
// OpenAI-shaped gateway protocol, so the existing ChatService (routing, quota,
// audit, failover) is reused unchanged. /v1/chat/completions is not touched.
package anthropic

import "encoding/json"

// Request is POST /v1/messages request body (Anthropic Messages API).
type Request struct {
	Model         string          `json:"model"`
	Messages      []Message       `json:"messages"`
	System        json.RawMessage `json:"system,omitempty"` // string or []ContentBlock
	MaxTokens     int             `json:"max_tokens"`
	Temperature   *float64        `json:"temperature,omitempty"`
	TopP          *float64        `json:"top_p,omitempty"`
	TopK          *int            `json:"top_k,omitempty"`
	StopSequences []string        `json:"stop_sequences,omitempty"`
	Stream        bool            `json:"stream,omitempty"`
	Tools         []Tool          `json:"tools,omitempty"`
	ToolChoice    json.RawMessage `json:"tool_choice,omitempty"` // auto|any|tool|none
	Metadata      *Metadata       `json:"metadata,omitempty"`
}

// Message is one Anthropic message. Content is a string or an array of blocks;
// json.RawMessage keeps both shapes without lossy pre-parsing.
type Message struct {
	Role    string          `json:"role"` // user | assistant
	Content json.RawMessage `json:"content"`
}

// ContentBlock is a single Anthropic content block. Type is one of:
// text, image, tool_use, tool_result.
type ContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	Source    *ImageSource    `json:"source,omitempty"`
	ID        string          `json:"id,omitempty"`         // tool_use
	Name      string          `json:"name,omitempty"`       // tool_use
	Input     json.RawMessage `json:"input,omitempty"`      // tool_use
	ToolUseID string          `json:"tool_use_id,omitempty"` // tool_result
	Content   json.RawMessage `json:"content,omitempty"`    // tool_result: string or blocks
	IsError   bool            `json:"is_error,omitempty"`   // tool_result
}

// ImageSource is an Anthropic image block source (base64 or url).
type ImageSource struct {
	Type      string `json:"type"` // base64 | url
	MediaType string `json:"media_type,omitempty"`
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
}

// Tool is an Anthropic tool definition (input_schema = JSON Schema).
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// Metadata carries optional Anthropic request metadata.
type Metadata struct {
	UserID string `json:"user_id,omitempty"`
}

// Response is the Anthropic Messages API response object.
type Response struct {
	ID           string        `json:"id"`
	Type         string        `json:"type"` // "message"
	Role         string        `json:"role"` // "assistant"
	Model        string        `json:"model"`
	Content      []ContentBlock `json:"content"`
	StopReason   string        `json:"stop_reason"` // end_turn|max_tokens|tool_use|stop_sequence
	StopSequence *string       `json:"stop_sequence"`
	Usage        Usage         `json:"usage"`
}

// Usage is Anthropic token usage.
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// ErrorResponse is the Anthropic error envelope.
type ErrorResponse struct {
	Type  string `json:"type"` // "error"
	Error struct {
		Type    string `json:"type"` // invalid_request_error|authentication_error|...
		Message string `json:"message"`
	} `json:"error"`
}

// --- SSE event payloads ---

type MessageStartEvent struct {
	Type    string   `json:"type"` // "message_start"
	Message Response `json:"message"`
}

type ContentBlockStartEvent struct {
	Type         string        `json:"type"` // "content_block_start"
	Index        int           `json:"index"`
	ContentBlock ContentBlock  `json:"content_block"`
}

type TextDelta struct {
	Type string `json:"type"` // "text_delta"
	Text string `json:"text"`
}

type InputJSONDelta struct {
	Type          string `json:"type"` // "input_json_delta"
	PartialJSON   string `json:"partial_json"`
}

type ContentBlockDeltaEvent struct {
	Type  string `json:"type"` // "content_block_delta"
	Index int    `json:"index"`
	Delta any    `json:"delta"`
}

type ContentBlockStopEvent struct {
	Type  string `json:"type"` // "content_block_stop"
	Index int    `json:"index"`
}

type MessageDeltaDelta struct {
	StopReason   string  `json:"stop_reason"`
	StopSequence *string `json:"stop_sequence"`
}

type MessageDeltaEvent struct {
	Type  string             `json:"type"` // "message_delta"
	Delta MessageDeltaDelta  `json:"delta"`
	Usage Usage              `json:"usage"`
}

type MessageStopEvent struct {
	Type string `json:"type"` // "message_stop"
}
