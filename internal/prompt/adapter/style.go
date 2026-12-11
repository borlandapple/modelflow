package adapter

import (
	"encoding/json"
	"strings"

	prompttypes "github.com/modelflow/modelflow/internal/prompt/types"
)

// ModelStyle 是目标模型的 Prompt 渲染风格。
type ModelStyle string

const (
	// StyleOpenAI 保持 OpenAI Compatible 的消息结构。
	StyleOpenAI ModelStyle = "openai"
	// StyleClaude 使用 Claude 的 XML System 与 Human/Assistant 分隔。
	StyleClaude ModelStyle = "claude"
	// StyleOllama 将消息渲染为模型模板文本。
	StyleOllama ModelStyle = "ollama"
	// StyleDeepSeek 与 OpenAI 兼容，并保留 reasoning_content。
	StyleDeepSeek ModelStyle = "deepseek"
)

// Ollama 内置模板名。
const (
	OllamaTemplateLlama3 = "llama3"
	OllamaTemplateQwen2  = "qwen2"
	OllamaTemplateChatML = "chatml"
)

// StyleOptions 是渲染选项。
type StyleOptions struct {
	// Style 为目标风格；空值按 OpenAI 处理。
	Style ModelStyle `json:"style"`
	// OllamaTemplate 仅在 Ollama 风格生效；空值按模型名推断。
	OllamaTemplate string `json:"ollama_template,omitempty"`
}

// RenderedMessage 是渲染后的单条消息。
type RenderedMessage struct {
	Role             string `json:"role"`
	Content          string `json:"content,omitempty"`
	Name             string `json:"name,omitempty"`
	ToolCallID       string `json:"tool_call_id,omitempty"`
	ReasoningContent string `json:"reasoning_content,omitempty"`
}

// RenderedPrompt 是适配后的目标模型请求结构。
//
// Claude / Ollama 风格使用 System + Prompt 文本字段；OpenAI / DeepSeek 使用 Messages。
// Tools / ToolChoice 保持原样透传，上游协议转换由 Provider Adapter 负责。
type RenderedPrompt struct {
	Style      ModelStyle        `json:"style"`
	Template   string            `json:"template,omitempty"`
	System     string            `json:"system,omitempty"`
	Messages   []RenderedMessage `json:"messages,omitempty"`
	Prompt     string            `json:"prompt,omitempty"`
	Tools      []json.RawMessage `json:"tools,omitempty"`
	ToolChoice json.RawMessage   `json:"tool_choice,omitempty"`
	Warnings   []string          `json:"warnings,omitempty"`
}

// DetectStyle 根据 Provider 类型与模型 ID 自动选择渲染风格。
func DetectStyle(providerType, modelID string) ModelStyle {
	p := strings.ToLower(strings.TrimSpace(providerType))
	m := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case p == "anthropic" || p == "claude" || strings.HasPrefix(m, "claude"):
		return StyleClaude
	case p == "ollama":
		return StyleOllama
	case p == "deepseek" || strings.HasPrefix(m, "deepseek"):
		return StyleDeepSeek
	default:
		return StyleOpenAI
	}
}

// DetectOllamaTemplate 根据模型名推断 Ollama 模板。
func DetectOllamaTemplate(modelID string) string {
	m := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.HasPrefix(m, "llama"):
		return OllamaTemplateLlama3
	case strings.HasPrefix(m, "qwen"):
		return OllamaTemplateQwen2
	default:
		return OllamaTemplateChatML
	}
}

// Render 将标准 Prompt 渲染为目标模型风格；不修改入参。
func Render(req *prompttypes.PromptRequest, opts StyleOptions) RenderedPrompt {
	out := RenderedPrompt{Style: opts.Style}
	if out.Style == "" {
		out.Style = StyleOpenAI
	}
	if req == nil {
		return out
	}

	out.Tools = append([]json.RawMessage(nil), req.Tools...)
	out.ToolChoice = append(json.RawMessage(nil), req.ToolChoice...)

	switch out.Style {
	case StyleClaude:
		renderClaude(req, &out)
	case StyleOllama:
		out.Template = opts.OllamaTemplate
		if out.Template == "" {
			out.Template = DetectOllamaTemplate(req.ModelID)
		}
		renderOllama(req, &out)
	case StyleDeepSeek:
		renderOpenAI(req, &out, true)
	default:
		renderOpenAI(req, &out, false)
	}
	return out
}

// renderOpenAI 渲染 OpenAI / DeepSeek 的消息数组。
func renderOpenAI(req *prompttypes.PromptRequest, out *RenderedPrompt, withReasoning bool) {
	for _, m := range req.Messages {
		role := prompttypes.NormalizeRole(m.Role)
		if role == prompttypes.RoleUnknown {
			role = m.Role
		}
		rm := RenderedMessage{
			Role:       role,
			Content:    m.Content,
			Name:       m.Name,
			ToolCallID: m.ToolCallID,
		}
		if withReasoning {
			rm.ReasoningContent = m.ReasoningContent
		}
		out.Messages = append(out.Messages, rm)
	}
}

// renderClaude 渲染 XML System 与 Human/Assistant 分隔文本。
//
// Claude 仅接受 user / assistant 交替的对话文本，连续的同一角色消息会合并，
// 并给出警告（格式合并，不改变消息内容）。
func renderClaude(req *prompttypes.PromptRequest, out *RenderedPrompt) {
	var system strings.Builder
	for _, m := range req.Messages {
		switch prompttypes.NormalizeRole(m.Role) {
		case prompttypes.RoleSystem:
			writeXMLBlock(&system, "system", m.Content)
		case prompttypes.RoleDeveloper:
			out.Warnings = append(out.Warnings, "Claude 风格没有 developer role，已并入 XML system 段")
			writeXMLBlock(&system, "developer", m.Content)
		}
	}
	out.System = system.String()

	var b strings.Builder
	if out.System != "" {
		b.WriteString(out.System)
	}
	lastRole := ""
	for _, m := range req.Messages {
		role := prompttypes.NormalizeRole(m.Role)
		content := m.Content
		switch role {
		case prompttypes.RoleSystem, prompttypes.RoleDeveloper:
			continue
		case prompttypes.RoleTool:
			if lastRole != prompttypes.RoleAssistant {
				out.Warnings = append(out.Warnings, "Claude 文本格式中 tool 消息未紧跟 assistant 消息")
			}
			content = `<tool_result tool_call_id="` + escapeXML(m.ToolCallID) + `">` + escapeXML(content) + `</tool_result>`
			role = prompttypes.RoleUser
		case prompttypes.RoleUser, prompttypes.RoleAssistant:
		default:
			out.Warnings = append(out.Warnings, "Claude 风格将未知 role 渲染为 user")
			role = prompttypes.RoleUser
		}

		if role == lastRole {
			out.Warnings = append(out.Warnings, "Claude 风格合并了连续的同角色消息")
			b.WriteString("\n\n")
			b.WriteString(content)
			continue
		}
		label := "Human"
		if role == prompttypes.RoleAssistant {
			label = "Assistant"
		}
		b.WriteString("\n\n")
		b.WriteString(label)
		b.WriteString(": ")
		b.WriteString(content)
		lastRole = role
	}
	b.WriteString("\n\nAssistant:")
	out.Prompt = b.String()
}

// renderOllama 按模板把消息渲染为单段文本。
func renderOllama(req *prompttypes.PromptRequest, out *RenderedPrompt) {
	var b strings.Builder
	for _, m := range req.Messages {
		role := prompttypes.NormalizeRole(m.Role)
		switch role {
		case prompttypes.RoleDeveloper:
			out.Warnings = append(out.Warnings, "Ollama 模板没有 developer role，按 system 渲染")
			role = prompttypes.RoleSystem
		case prompttypes.RoleSystem, prompttypes.RoleUser, prompttypes.RoleAssistant, prompttypes.RoleTool:
		default:
			out.Warnings = append(out.Warnings, "Ollama 模板将未知 role 渲染为 user")
			role = prompttypes.RoleUser
		}

		switch out.Template {
		case OllamaTemplateLlama3:
			b.WriteString("<|start_header_id|>")
			b.WriteString(role)
			b.WriteString("<|end_header_id|>\n\n")
			b.WriteString(m.Content)
			b.WriteString("<|eot_id|>\n")
		default: // qwen2 与 chatml 均使用 ChatML 标记
			b.WriteString("<|im_start|>")
			b.WriteString(role)
			b.WriteString("\n")
			b.WriteString(m.Content)
			b.WriteString("<|im_end|>\n")
		}
	}

	switch out.Template {
	case OllamaTemplateLlama3:
		b.WriteString("<|start_header_id|>assistant<|end_header_id|>\n\n")
	default:
		b.WriteString("<|im_start|>assistant\n")
	}
	out.Prompt = b.String()
}

func writeXMLBlock(b *strings.Builder, tag, content string) {
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	b.WriteString("<")
	b.WriteString(tag)
	b.WriteString(">\n")
	b.WriteString(escapeXML(strings.TrimSpace(content)))
	b.WriteString("\n</")
	b.WriteString(tag)
	b.WriteString(">")
}

func escapeXML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
