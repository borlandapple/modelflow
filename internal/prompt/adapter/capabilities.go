package adapter

import (
	"context"
	"reflect"
	"strings"
	"time"
)

// CapabilityState 是单项能力的状态（docs/05-prompt/06 4.3 节）。
// unknown 不得当作 supported；strict 模式下 unsupported/degraded 均视为不可用。
type CapabilityState string

const (
	CapabilityUnknown     CapabilityState = "unknown"
	CapabilitySupported   CapabilityState = "supported"
	CapabilityUnsupported CapabilityState = "unsupported"
	CapabilityDegraded    CapabilityState = "degraded"
)

// CapabilityMetadata 记录能力来源与验证状态。
// Provider 默认配置只算中等可信；管理员手动配置需另行验证，模型名推断不得作为生产依据。
type CapabilityMetadata struct {
	Source        string     `json:"source,omitempty"`
	Verified      bool       `json:"verified"`
	VerifiedAt    *time.Time `json:"verified_at,omitempty"`
	Confidence    string     `json:"confidence,omitempty"`
	Version       string     `json:"version,omitempty"`
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
}

// Capabilities 是模型能力声明（按 docs/05-prompt/06 4.2 节扩展）。
//
// bool 字段为 true 或 States 显式标记 supported 时才视为可用；
// States 未声明且 bool 为 false 表示 unknown，不是已验证的 unsupported。
type Capabilities struct {
	ChatCompletion bool `json:"chat_completion"`

	// 角色能力
	SystemRole    bool `json:"system_role"`
	DeveloperRole bool `json:"developer_role"`

	// Tool Calling 能力
	ToolCalling         bool `json:"tool_calling"`
	ParallelToolCalling bool `json:"parallel_tool_calling"`

	// Structured Outputs 能力
	JSONMode   bool `json:"json_mode"`
	JSONSchema bool `json:"json_schema"`

	// 多模态能力
	ImageInput  bool `json:"image_input"`
	AudioInput  bool `json:"audio_input"`
	AudioOutput bool `json:"audio_output"`
	VideoInput  bool `json:"video_input"`

	// 基本特性
	Streaming     bool `json:"streaming"`
	Reasoning     bool `json:"reasoning"`
	PromptCaching bool `json:"prompt_caching"`

	// Token 限制（0 表示未知/未声明，由 BudgetManager 拒绝超窗口请求）
	MaxContextTokens int64 `json:"max_context_tokens"`
	MaxOutputTokens  int64 `json:"max_output_tokens"`

	// 参数/内容类型白名单（空切片表示未声明，不代表全部支持）
	SupportedParameters   []string                   `json:"supported_parameters,omitempty"`
	SupportedContentTypes []string                   `json:"supported_content_types,omitempty"`
	States                map[string]CapabilityState `json:"states,omitempty"`
	Metadata              CapabilityMetadata         `json:"metadata,omitempty"`
}

// DefaultCapabilities 返回最严格的安全默认（全部 unknown/unsupported，由 Registry 明确开启）。
func DefaultCapabilities() Capabilities { return Capabilities{} }

// IsZero 报告是否未声明任何能力。含切片/映射，不能用结构体相等比较。
func (c Capabilities) IsZero() bool { return reflect.DeepEqual(c, Capabilities{}) }

// State 返回单项能力状态：显式 States 优先，其次按 bool/窗口字段推断。
func (c Capabilities) State(name string) CapabilityState {
	key := strings.ToLower(strings.TrimSpace(name))
	if s, ok := c.States[key]; ok {
		return s
	}
	switch key {
	case "chat_completion":
		return boolState(c.ChatCompletion)
	case "system_role":
		return boolState(c.SystemRole)
	case "developer_role":
		return boolState(c.DeveloperRole)
	case "tool_calling":
		return boolState(c.ToolCalling)
	case "parallel_tool_calling":
		return boolState(c.ParallelToolCalling)
	case "json_mode":
		return boolState(c.JSONMode)
	case "json_schema":
		return boolState(c.JSONSchema)
	case "image_input":
		return boolState(c.ImageInput)
	case "audio_input":
		return boolState(c.AudioInput)
	case "audio_output":
		return boolState(c.AudioOutput)
	case "video_input":
		return boolState(c.VideoInput)
	case "streaming":
		return boolState(c.Streaming)
	case "reasoning":
		return boolState(c.Reasoning)
	case "prompt_caching":
		return boolState(c.PromptCaching)
	case "max_context_tokens":
		if c.MaxContextTokens > 0 {
			return CapabilitySupported
		}
	}
	return CapabilityUnknown
}

func boolState(supported bool) CapabilityState {
	if supported {
		return CapabilitySupported
	}
	return CapabilityUnknown
}

// Available 报告能力在严格模式下是否可用（unknown/degraded 均不可用）。
func (c Capabilities) Available(name string) bool { return c.State(name) == CapabilitySupported }

func markSupported(c *Capabilities, name string) {
	if c.States == nil {
		c.States = make(map[string]CapabilityState)
	}
	c.States[name] = CapabilitySupported
}

// OpenAICapabilities 是 OpenAI 风格模型的能力集。
func OpenAICapabilities() Capabilities {
	c := Capabilities{
		ChatCompletion:      true,
		SystemRole:          true,
		DeveloperRole:       true,
		ToolCalling:         true,
		ParallelToolCalling: true,
		JSONMode:            true,
		JSONSchema:          true,
		Streaming:           true,
		PromptCaching:       true,
	}
	fillStates(&c)
	return c
}

// OllamaCapabilities 是 Ollama 本地模型的典型能力集（取决于具体模型，仅作示例）。
func OllamaCapabilities() Capabilities {
	c := Capabilities{
		ChatCompletion: true,
		SystemRole:     true,
		ToolCalling:    true,
		JSONMode:       true,
		Streaming:      true,
	}
	fillStates(&c)
	return c
}

func fillStates(c *Capabilities) {
	for name, ok := range map[string]bool{
		"chat_completion": c.ChatCompletion, "system_role": c.SystemRole,
		"developer_role": c.DeveloperRole, "tool_calling": c.ToolCalling,
		"parallel_tool_calling": c.ParallelToolCalling, "json_mode": c.JSONMode,
		"json_schema": c.JSONSchema, "image_input": c.ImageInput,
		"audio_input": c.AudioInput, "audio_output": c.AudioOutput,
		"video_input": c.VideoInput, "streaming": c.Streaming,
		"reasoning": c.Reasoning, "prompt_caching": c.PromptCaching,
	} {
		if ok {
			markSupported(c, name)
		}
	}
}

// ProviderCapabilities 返回按 Provider 类型维护的默认能力集。
// 这些只是适配器默认配置（中等可信、Verified=false），不能替代 Model Registry 的声明。
func ProviderCapabilities(providerType string) (Capabilities, bool) {
	p := strings.ToLower(strings.TrimSpace(providerType))
	var c Capabilities
	switch p {
	case "openai":
		c = OpenAICapabilities()
	case "deepseek":
		c = Capabilities{
			ChatCompletion: true, SystemRole: true, ToolCalling: true,
			ParallelToolCalling: true, JSONMode: true, JSONSchema: true,
			Streaming: true, Reasoning: true,
		}
	case "ollama":
		c = OllamaCapabilities()
	case "anthropic", "claude":
		c = Capabilities{
			ChatCompletion: true, SystemRole: true, ToolCalling: true,
			ParallelToolCalling: true, Streaming: true, Reasoning: true,
			PromptCaching: true, ImageInput: true,
		}
	case "gemini":
		c = Capabilities{
			ChatCompletion: true, SystemRole: true, ToolCalling: true,
			ParallelToolCalling: true, JSONMode: true, Streaming: true,
			Reasoning: true, ImageInput: true, AudioInput: true, VideoInput: true,
		}
	case "moonshot", "zhipu":
		c = Capabilities{
			ChatCompletion: true, SystemRole: true, ToolCalling: true,
			JSONMode: true, Streaming: true,
		}
	default:
		// openai_compatible 与未知类型不做能力假设，交由注册表显式声明。
		return DefaultCapabilities(), false
	}
	fillStates(&c)
	c.Metadata = CapabilityMetadata{Source: "provider_profile:" + p, Confidence: "medium", Version: "v2"}
	c.SupportedContentTypes = append([]string(nil), c.SupportedContentTypes...)
	return c, true
}

// CapabilityInfo 是 Model Registry 暴露给适配器的最小能力视图。
type CapabilityInfo struct {
	ProviderType          string
	ModelID               string
	TenantID              string
	Tags                  []string
	ContextWindow         int64
	MaxOutputTokens       int64
	SupportedParameters   []string
	SupportedContentTypes []string
	Metadata              CapabilityMetadata
}

// CapabilitiesFromInfo 把注册表的能力标签/窗口转换为 Capabilities。
// 注册表是事实来源：这里不会用 Provider 默认配置补齐标签未声明的能力。
func CapabilitiesFromInfo(info CapabilityInfo) Capabilities {
	c := DefaultCapabilities()
	c.MaxContextTokens = info.ContextWindow
	c.MaxOutputTokens = info.MaxOutputTokens
	c.SupportedParameters = append([]string(nil), info.SupportedParameters...)
	c.SupportedContentTypes = append([]string(nil), info.SupportedContentTypes...)
	c.Metadata = info.Metadata
	if c.Metadata.Source == "" {
		c.Metadata.Source = "model_registry"
		c.Metadata.Confidence = "high"
	}
	if c.Metadata.Version == "" {
		c.Metadata.Version = "v2"
	}

	for _, raw := range info.Tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" {
			continue
		}
		applyTag(&c, tag)
	}
	return c
}

func applyTag(c *Capabilities, tag string) {
	switch tag {
	case "chat", "chat_completion":
		c.ChatCompletion = true
		markSupported(c, "chat_completion")
	case "system", "system_role":
		c.SystemRole = true
		markSupported(c, "system_role")
	case "developer", "developer_role":
		c.DeveloperRole = true
		markSupported(c, "developer_role")
	case "tool", "tools", "tool_call", "tool_calling":
		c.ToolCalling = true
		markSupported(c, "tool_calling")
	case "parallel_tool", "parallel_tool_calling", "parallel_tool_calls":
		c.ParallelToolCalling = true
		markSupported(c, "parallel_tool_calling")
	case "json", "json_output", "json_mode":
		c.JSONMode = true
		markSupported(c, "json_mode")
	case "json_schema", "structured_output":
		c.JSONSchema = true
		markSupported(c, "json_schema")
	case "image", "vision", "image_input":
		c.ImageInput = true
		markSupported(c, "image_input")
		addUnique(&c.SupportedContentTypes, "image")
	case "audio_input":
		c.AudioInput = true
		markSupported(c, "audio_input")
		addUnique(&c.SupportedContentTypes, "audio")
	case "audio_output":
		c.AudioOutput = true
		markSupported(c, "audio_output")
	case "video_input":
		c.VideoInput = true
		markSupported(c, "video_input")
		addUnique(&c.SupportedContentTypes, "video")
	case "streaming", "stream":
		c.Streaming = true
		markSupported(c, "streaming")
	case "reasoning", "thinking":
		c.Reasoning = true
		markSupported(c, "reasoning")
	case "prompt_caching", "caching":
		c.PromptCaching = true
		markSupported(c, "prompt_caching")
	}
	// "code" 等未知标签原样记录为参数，不推断成某个 bool 能力。
	if _, known := map[string]bool{
		"chat": true, "chat_completion": true, "system": true, "system_role": true,
		"developer": true, "developer_role": true, "tool": true, "tools": true,
		"tool_call": true, "tool_calling": true, "parallel_tool": true,
		"parallel_tool_calling": true, "parallel_tool_calls": true, "json": true,
		"json_output": true, "json_mode": true, "json_schema": true,
		"structured_output": true, "image": true, "vision": true, "image_input": true,
		"audio_input": true, "audio_output": true, "video_input": true,
		"streaming": true, "stream": true, "reasoning": true, "thinking": true,
		"prompt_caching": true, "caching": true,
	}[tag]; !known {
		addUnique(&c.SupportedParameters, tag)
	}
}

func addUnique(list *[]string, v string) {
	for _, item := range *list {
		if item == v {
			return
		}
	}
	*list = append(*list, v)
}

// CapabilityLookup 是 Model Registry 查询端口，由装配层用 provider 仓库实现。
// 查询失败/未命中时 RegistryResolver 回退到 Provider 默认配置，绝不猜测模型名。
type CapabilityLookup interface {
	LookupCapabilities(ctx context.Context, tenantID, providerType, modelID string) (*CapabilityInfo, error)
}

// CapabilityResolver 端口：根据模型 ID / Provider 类型返回能力集。
type CapabilityResolver interface {
	Resolve(providerType, modelID string) (Capabilities, bool)
}

// DefaultResolver 是内置默认能力解析器（Provider 类型 → 中等可信能力集）。
type DefaultResolver struct{}

func NewDefaultResolver() *DefaultResolver { return &DefaultResolver{} }

func (r *DefaultResolver) Resolve(providerType, _ string) (Capabilities, bool) {
	return ProviderCapabilities(providerType)
}

// RegistryResolver 优先查询 Model Registry，查不到再回退 Provider 默认配置。
type RegistryResolver struct {
	Lookup   CapabilityLookup
	Fallback CapabilityResolver
}

func NewRegistryResolver(lookup CapabilityLookup, fallback CapabilityResolver) *RegistryResolver {
	return &RegistryResolver{Lookup: lookup, Fallback: fallback}
}

func (r *RegistryResolver) Resolve(providerType, modelID string) (Capabilities, bool) {
	return r.ResolveContext(context.Background(), "", providerType, modelID)
}

func (r *RegistryResolver) ResolveContext(ctx context.Context, tenantID, providerType, modelID string) (Capabilities, bool) {
	if r == nil {
		return DefaultCapabilities(), false
	}
	if r.Lookup != nil && modelID != "" {
		info, err := r.Lookup.LookupCapabilities(ctx, tenantID, providerType, modelID)
		if err == nil && info != nil {
			caps := CapabilitiesFromInfo(*info)
			if !caps.IsZero() {
				return caps, true
			}
		}
	}
	if r.Fallback != nil {
		return r.Fallback.Resolve(providerType, modelID)
	}
	return DefaultCapabilities(), false
}
