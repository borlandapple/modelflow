// Package types 定义 Prompt 引擎的领域模型。
package types

import (
	"encoding/json"
	"strings"
)

// Role 是标准化后的消息角色。
const (
	RoleSystem    = "system"
	RoleDeveloper = "developer"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
	RoleUnknown   = "unknown"
)

// MessageCategory 描述消息在 Prompt 中的结构位置。
const (
	CategorySystem      = "system"
	CategoryDeveloper   = "developer"
	CategoryHistory     = "history"
	CategoryCurrentUser = "current_user"
	CategoryTool        = "tool"
	CategoryUnknown     = "unknown"
)

// Message 是标准化 Prompt 片段。
type Message struct {
	Role       string `json:"role"`
	Content    string `json:"content"`
	Name       string `json:"name,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
	// ReasoningContent 是 DeepSeek 推理模型返回的思维链字段（仅响应侧使用）。
	ReasoningContent string `json:"reasoning_content,omitempty"`
}

// NormalizeRole 将上游角色名映射为内部标准角色。
func NormalizeRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleSystem:
		return RoleSystem
	case RoleDeveloper:
		return RoleDeveloper
	case RoleUser:
		return RoleUser
	case RoleAssistant:
		return RoleAssistant
	case RoleTool, "function":
		return RoleTool
	default:
		return RoleUnknown
	}
}

// IsProtectedRole 返回该角色是否默认整体受保护（不可被规则优化改写）。
//
// system / developer 默认受保护（可通过 OptimizeSystem 显式放宽）；
// assistant / tool / unknown 消息在 P04 中不做改写，避免破坏上下文。
func IsProtectedRole(role string) bool {
	switch NormalizeRole(role) {
	case RoleUser:
		return false
	default:
		return true
	}
}

// Options 是单次优化请求的可选开关（覆盖规则配置中的默认值）。
type Options struct {
	// OptimizeSystem 显式允许精简 System Prompt（默认 false：System 段整体受保护）。
	OptimizeSystem bool `json:"optimize_system"`
	// CompressHistory 显式允许压缩较早历史消息（默认 false）。
	CompressHistory bool `json:"compress_history"`
	// KeepRecentMessages 历史压缩时保留的最近消息条数（默认 6，最小 2）。
	KeepRecentMessages int `json:"keep_recent_messages"`
	// DisableWhitespace 关闭空白压缩。
	DisableWhitespace bool `json:"disable_whitespace"`
	// DisableDeduplicate 关闭重复语句合并。
	DisableDeduplicate bool `json:"disable_deduplicate"`
	// ProtectKeywords 额外需要保护的关键词（大小写不敏感的字面量匹配）。
	ProtectKeywords []string `json:"protect_keywords"`
	// MinSizeRatio 覆盖最小长度比例（默认 0.6）。
	MinSizeRatio float64 `json:"min_size_ratio"`
	// IntelligentOptimize 显式允许智能优化（仅当规则优化后 Token 仍有节省空间且启用智能优化配置时触发）。
	IntelligentOptimize bool `json:"intelligent_optimize"`
	// IntelligentMode 智能优化模式：conservative / balanced / aggressive（默认 balanced）。
	IntelligentMode string `json:"intelligent_mode,omitempty"`
}

// PromptRequest 是一次规则优化请求。
type PromptRequest struct {
	RequestID   string            `json:"request_id"`
	TenantID    string            `json:"tenant_id"`
	ModelID     string            `json:"model_id"`
	Messages    []Message         `json:"messages"`
	Tools       []json.RawMessage `json:"tools,omitempty"`
	ToolChoice  json.RawMessage   `json:"tool_choice,omitempty"`
	OptimizeAll bool              `json:"optimize_all"`
	Options     Options           `json:"options"`
	// ProviderType 是目标 Provider 类型（如 openai / claude / ollama / deepseek），用于自动选择渲染风格。
	ProviderType string `json:"provider_type,omitempty"`
}

// CloneMessages 深拷贝消息切片，避免优化过程修改调用方数据。
func CloneMessages(msgs []Message) []Message {
	if msgs == nil {
		return nil
	}
	out := make([]Message, len(msgs))
	copy(out, msgs)
	return out
}

// AnalyzedMessage 是结构分析后的单条消息。
type AnalyzedMessage struct {
	Index      int                 `json:"index"`
	Role       string              `json:"role"`
	Category   string              `json:"category"`
	Protected  bool                `json:"protected"`
	Reason     string              `json:"reason,omitempty"`
	Fragments  []ProtectedFragment `json:"fragments,omitempty"`
	Tokens     int                 `json:"tokens"`
	CharLength int                 `json:"char_length"`
}

// AnalyzeStats 汇总结构分析结果。
type AnalyzeStats struct {
	TotalMessages      int `json:"total_messages"`
	SystemMessages     int `json:"system_messages"`
	DeveloperMessages  int `json:"developer_messages"`
	UserMessages       int `json:"user_messages"`
	AssistantMessages  int `json:"assistant_messages"`
	ToolMessages       int `json:"tool_messages"`
	HistoryMessages    int `json:"history_messages"`
	ProtectedFragments int `json:"protected_fragments"`
	TotalTokens        int `json:"total_tokens"`
}

// AnalyzedPrompt 是结构分析器的输出。
type AnalyzedPrompt struct {
	RequestID  string            `json:"request_id"`
	Messages   []AnalyzedMessage `json:"messages"`
	Tools      []json.RawMessage `json:"tools,omitempty"`
	HasSystem  bool              `json:"has_system"`
	HasTools   bool              `json:"has_tools"`
	UserTurns  int               `json:"user_turns"`
	Stats      AnalyzeStats      `json:"stats"`
	Warnings   []string          `json:"warnings,omitempty"`
	Optimized  bool              `json:"-"`
	DetectorID string            `json:"-"`
}
