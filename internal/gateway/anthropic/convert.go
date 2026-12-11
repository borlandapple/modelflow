package anthropic

import (
	"encoding/json"
	"fmt"
	"strings"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
)

// ParseContent parses a message content that may be a plain string or an array
// of content blocks into ordered blocks.
func ParseContent(raw json.RawMessage) ([]ContentBlock, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	// Try a plain string first.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if s == "" {
			return nil, nil
		}
		return []ContentBlock{{Type: "text", Text: s}}, nil
	}
	var blocks []ContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, fmt.Errorf("content must be a string or an array of blocks: %w", err)
	}
	return blocks, nil
}

// ParseSystem parses the top-level system field (string or text blocks) into a
// single system prompt string.
func ParseSystem(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	blocks, err := ParseContent(raw)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n"), nil
}

// ToChatRequest converts an Anthropic Messages request to the internal gateway
// ChatRequest. Tool definitions are converted to OpenAI function shape.
//
// Tool Use blocks are rendered as readable text markers because the internal
// protocol (and every provider adapter) currently carries message content as a
// plain string only. This preserves the full information (tool name, JSON input,
// result, error flag) for the model without requiring an end-to-end tool_calls
// pipeline that does not exist yet.
func ToChatRequest(req Request) (*gwife.ChatRequest, error) {
	if strings.TrimSpace(req.Model) == "" {
		return nil, fmt.Errorf("model is required")
	}
	if req.MaxTokens <= 0 {
		return nil, fmt.Errorf("max_tokens is required and must be positive")
	}
	if len(req.Messages) == 0 {
		return nil, fmt.Errorf("messages is required")
	}

	system, err := ParseSystem(req.System)
	if err != nil {
		return nil, err
	}

	msgs := make([]gwife.Message, 0, len(req.Messages)+1)
	if system != "" {
		msgs = append(msgs, gwife.Message{Role: "system", Content: system})
	}
	for i, m := range req.Messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role != "user" && role != "assistant" {
			return nil, fmt.Errorf("messages[%d]: role must be user or assistant, got %q", i, m.Role)
		}
		blocks, err := ParseContent(m.Content)
		if err != nil {
			return nil, fmt.Errorf("messages[%d]: %w", i, err)
		}
		text, err := renderBlocks(blocks)
		if err != nil {
			return nil, fmt.Errorf("messages[%d]: %w", i, err)
		}
		if strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("messages[%d]: content is empty", i)
		}
		msgs = append(msgs, gwife.Message{Role: role, Content: text})
	}

	tools := make([]gwife.Tool, 0, len(req.Tools))
	for i, t := range req.Tools {
		if strings.TrimSpace(t.Name) == "" {
			return nil, fmt.Errorf("tools[%d]: name is required", i)
		}
		schema := t.InputSchema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		var pt gwife.Tool
		pt.Type = "function"
		pt.Function.Name = t.Name
		pt.Function.Description = t.Description
		pt.Function.Parameters = json.RawMessage(schema)
		tools = append(tools, pt)
	}

	toolChoice, err := convertToolChoice(req.ToolChoice)
	if err != nil {
		return nil, err
	}

	maxTokens := req.MaxTokens
	out := &gwife.ChatRequest{
		Model:       req.Model,
		Messages:    msgs,
		MaxTokens:   &maxTokens,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		Stream:      req.Stream,
		Tools:       tools,
		ToolChoice:  toolChoice,
	}
	if req.Metadata != nil && req.Metadata.UserID != "" {
		out.Metadata = map[string]any{"user_id": req.Metadata.UserID}
	}
	return out, nil
}

// convertToolChoice maps Anthropic tool_choice to OpenAI function shape.
// Anthropic: "auto"|"any"|"none"|{"type":"tool","name":"x"}.
func convertToolChoice(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		switch s {
		case "auto":
			return "auto", nil
		case "any":
			return "required", nil
		case "none":
			return "none", nil
		default:
			return nil, fmt.Errorf("invalid tool_choice %q", s)
		}
	}
	var obj struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("invalid tool_choice: %w", err)
	}
	if obj.Type == "tool" && obj.Name != "" {
		return map[string]any{
			"type":     "function",
			"function": map[string]any{"name": obj.Name},
		}, nil
	}
	return "auto", nil
}

// renderBlocks renders Anthropic content blocks to a plain string that the
// internal pipeline can carry. Text is kept verbatim; tool interactions are
// marked with stable, parseable prefixes.
func renderBlocks(blocks []ContentBlock) (string, error) {
	var parts []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		case "image":
			// Internal protocol has no multimodal content; keep a note so the
			// model is aware an image was provided instead of silently dropping it.
			if b.Source != nil {
				parts = append(parts, fmt.Sprintf("[image: %s (%s) omitted: multimodal input unsupported]",
					b.Source.Type, b.Source.MediaType))
			} else {
				parts = append(parts, "[image omitted: multimodal input unsupported]")
			}
		case "tool_use":
			input := string(b.Input)
			if input == "" {
				input = "{}"
			}
			parts = append(parts, fmt.Sprintf("[tool_use id=%s name=%s input=%s]",
				b.ID, b.Name, input))
		case "tool_result":
			content, err := resultText(b.Content)
			if err != nil {
				return "", err
			}
			flag := ""
			if b.IsError {
				flag = " error=true"
			}
			parts = append(parts, fmt.Sprintf("[tool_result tool_use_id=%s%s content=%s]",
				b.ToolUseID, flag, content))
		default:
			parts = append(parts, fmt.Sprintf("[unsupported content block: %s]", b.Type))
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

func resultText(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	blocks, err := ParseContent(raw)
	if err != nil {
		return string(raw), nil
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n"), nil
}

// ToResponse converts an internal gateway ChatResponse to an Anthropic Message.
func ToResponse(resp *gwife.ChatResponse) *Response {
	out := &Response{
		ID:           resp.ID,
		Type:         "message",
		Role:         "assistant",
		Model:        resp.Model,
		Content:      make([]ContentBlock, 0, 1),
		StopReason:   "",
		StopSequence: nil,
		Usage: Usage{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
		},
	}
	var text strings.Builder
	if len(resp.Choices) > 0 {
		text.WriteString(resp.Choices[0].Message.Content)
		out.StopReason = mapFinishReason(resp.Choices[0].FinishReason)
	}
	if text.Len() > 0 {
		out.Content = append(out.Content, ContentBlock{Type: "text", Text: text.String()})
	}
	if out.StopReason == "" {
		out.StopReason = "end_turn"
	}
	return out
}

// mapFinishReason maps OpenAI finish reasons to Anthropic stop reasons.
func mapFinishReason(reason string) string {
	switch strings.ToLower(reason) {
	case "length":
		return "max_tokens"
	case "tool_calls":
		return "tool_use"
	case "stop_sequence":
		return "stop_sequence"
	case "stop", "end_turn", "":
		return "end_turn"
	default:
		return "end_turn"
	}
}
