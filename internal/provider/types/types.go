// Package types holds Provider domain types.
package types

import (
	"context"
	"time"
)

// ProviderType identifies the adapter type.
type ProviderType string

const (
	ProviderTypeOllama           ProviderType = "ollama"
	ProviderTypeOpenAI           ProviderType = "openai"
	ProviderTypeDeepSeek         ProviderType = "deepseek"
	ProviderTypeOpenAICompatible ProviderType = "openai_compatible"
	// ProviderTypeVolcAgentPlan / ProviderTypeVolcCodingPlan 是火山方舟订阅制套餐。
	// 走 OpenAI 兼容 /v3 端点，但必须用套餐专属 API Key（不能混用平台 Key），
	// 因此单独建类型，便于在管理页区分并配置默认端点。
	ProviderTypeVolcAgentPlan  ProviderType = "volc_agent_plan"
	ProviderTypeVolcCodingPlan ProviderType = "volc_coding_plan"
	// ProviderTypeAliyunTokenPlan 是阿里云百炼 Token Plan（个人版/团队版）。
	// 使用 sk-sp- 套餐专属 Key 和独立的 OpenAI 兼容端点，不能混用百炼按量或 Coding Plan。
	ProviderTypeAliyunTokenPlan ProviderType = "aliyun_token_plan"
	// ProviderTypeAliyunCodingPlan 是阿里云百炼 Coding Plan（固定月费订阅）。
	// 使用套餐专属 Key（sk-sp-）和独立端点，不能与 Token Plan / 按量付费混用。
	ProviderTypeAliyunCodingPlan ProviderType = "aliyun_coding_plan"
	// ProviderTypeAliyunPayg 是百炼按量付费（后付费）。
	// 使用 sk- 开头的百炼 API Key；默认端点为华北2（北京），其他地域需手动填写。
	ProviderTypeAliyunPayg ProviderType = "aliyun_payg"
	// ProviderTypeGlmPayg 是智谱开放平台按量付费（标准 API，后付费）。
	// 使用标准 API Key 和 /api/paas/v4 端点，按 token 计费，不消耗 Coding Plan 套餐额度。
	ProviderTypeGlmPayg ProviderType = "glm_payg"
	// ProviderTypeGlmCodingPlan 是智谱 GLM Coding Plan 订阅套餐。
	// 使用套餐专属 Key 和 /api/coding/paas/v4 端点，消耗套餐额度，不能与标准 API 混用。
	// Anthropic 协议（/api/anthropic）走网关入站兼容层，出站统一走 OpenAI 兼容端点。
	ProviderTypeGlmCodingPlan ProviderType = "glm_coding_plan"
	// ProviderTypeKimiPayg 是月之暗面 Kimi API 开放平台按量付费（标准 API）。
	// 使用平台标准 Key 和 /v1 端点，模型 ID 带 kimi- 前缀（如 kimi-k3.1-pro）。
	ProviderTypeKimiPayg ProviderType = "kimi_payg"
	// ProviderTypeKimiCodingPlan 是 Kimi Code 会员订阅（coding plan）。
	// 使用会员发放的专属 Key 和 /coding/v1 端点，走订阅额度，与按量 API Key 不通用。
	ProviderTypeKimiCodingPlan ProviderType = "kimi_coding_plan"
	// ProviderTypeMinimaxPayg 是 MiniMax 开放平台按量付费（标准 API）。
	// 使用 sk-api- 开头的 Key 和 /v1 端点，按 Token 后付费。
	ProviderTypeMinimaxPayg ProviderType = "minimax_payg"
	// ProviderTypeMinimaxMPlan 是 MiniMax M Plan 订阅（旧 Coding Plan / Token Plan）。
	// 使用 sk-cp- 开头的订阅 Key，与按量 Key 不通用；端点主机与按量相同。
	ProviderTypeMinimaxMPlan ProviderType = "minimax_m_plan"
	// ProviderTypeBaiduPayg 是百度千帆按量付费（标准 API）。
	// 使用千帆通用 API Key 和 /v2 端点，按 Token 后付费，计费与订阅 Key 不互通。
	ProviderTypeBaiduPayg ProviderType = "baidu_payg"
	// ProviderTypeBaiduTokenPlan 是百度千帆 Token Plan 订阅（企业版）。
	// 使用订阅专属 Key 和 /v2/tokenplan/team 端点；个人版/福利包可把 base_url
	// 改为 /v2 并填入对应专属 Key，切勿与按量 Key 混用。
	ProviderTypeBaiduTokenPlan ProviderType = "baidu_token_plan"
	// ProviderTypeHunyuanPayg 是腾讯云 TokenHub 按量付费（含混元自研模型）。
	// 使用 TokenHub API Key 和 /v1 端点，按 Token 后付费。
	ProviderTypeHunyuanPayg ProviderType = "hunyuan_payg"
	// ProviderTypeHunyuanTokenPlan 是腾讯云 Token Plan 订阅（通用 / Hy 套餐共用 Key）。
	// 使用 sk-tp- 订阅 Key 和 /plan/v3 端点，额度与按量账户互不通用。
	ProviderTypeHunyuanTokenPlan ProviderType = "hunyuan_token_plan"
	// ProviderTypeAnthropicPayg 是 Anthropic 官方 API 按量付费（出站 Provider）。
	// 与其余云 Provider 不同，它使用 Anthropic 原生 Messages 协议
	// （POST /v1/messages + x-api-key + anthropic-version），不走 OpenAI 兼容端点。
	// 入站 Anthropic 兼容层（/v1/messages）仍保留在网关侧，与本类型互不冲突。
	ProviderTypeAnthropicPayg ProviderType = "anthropic_payg"
	// ProviderTypeVolcPayg 是火山方舟按量付费（标准 OpenAI 兼容 /v3）。
	// 使用方舟平台按量 API Key，与 Agent/Coding Plan 订阅 Key 不通用。
	ProviderTypeVolcPayg ProviderType = "volc_payg"
	// ProviderTypeSiliconflowPayg 是硅基流动按量付费（OpenAI 兼容 /v1）。
	ProviderTypeSiliconflowPayg ProviderType = "siliconflow_payg"
	// ProviderTypeGeminiPayg 是 Google Gemini 开放平台按量付费，走 OpenAI 兼容端点。
	ProviderTypeGeminiPayg ProviderType = "gemini_payg"
	// ProviderTypeXaiPayg 是 xAI Grok 开放平台按量付费（OpenAI 兼容 /v1）。
	ProviderTypeXaiPayg ProviderType = "xai_payg"
	// ProviderTypeOpenrouterPayg 是 OpenRouter 聚合网关按量付费（OpenAI 兼容 /api/v1）。
	ProviderTypeOpenrouterPayg ProviderType = "openrouter_payg"
	// ProviderTypeXiaomiMimoPayg 是小米 MiMo 开放平台按量付费（OpenAI 兼容 /v1）。
	// Token Plan 订阅需把 base_url 改为 token-plan-cn.xiaomimimo.com/v1 并用 tp-/ttp- Key。
	ProviderTypeXiaomiMimoPayg ProviderType = "xiaomi_mimo_payg"
)

// VolcAgentPlanBaseURL / VolcCodingPlanBaseURL are the official OpenAI-compatible
// (/v3) endpoints for Ark subscription plans. They are the single source of
// truth shared by the admin handler (auto-fill) and the adapter (fallback).
const (
	VolcAgentPlanBaseURL  = "https://ark.cn-beijing.volces.com/api/plan/v3"
	VolcCodingPlanBaseURL = "https://ark.cn-beijing.volces.com/api/coding/v3"
	// AliyunTokenPlanBaseURL 是百炼 Token Plan 的 OpenAI 兼容端点（华北2/北京）。
	AliyunTokenPlanBaseURL = "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1"
	// AliyunCodingPlanBaseURL 是百炼 Coding Plan 的 OpenAI 兼容端点（中国站）。
	AliyunCodingPlanBaseURL = "https://coding.dashscope.aliyuncs.com/v1"
	// AliyunPaygBaseURL 是百炼按量付费的 OpenAI 兼容端点（华北2/北京）。
	// 其他地域：新加坡 dashscope-intl / 弗吉尼亚 dashscope-us，需在管理页手填。
	AliyunPaygBaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	// GlmPaygBaseURL 是智谱开放平台标准 API（按量付费）的 OpenAI 兼容端点。
	GlmPaygBaseURL = "https://open.bigmodel.cn/api/paas/v4"
	// GlmCodingPlanBaseURL 是 GLM Coding Plan 套餐的 OpenAI 兼容端点。
	// 必须使用 /api/coding/paas/v4，与标准 API 的 /api/paas/v4 额度互不通用。
	GlmCodingPlanBaseURL = "https://open.bigmodel.cn/api/coding/paas/v4"
	// KimiPaygBaseURL 是月之暗面 Kimi API 开放平台（按量）国内站 OpenAI 兼容端点。
	// 国际站为 https://api.moonshot.ai/v1，Key 与站点必须匹配。
	KimiPaygBaseURL = "https://api.moonshot.cn/v1"
	// KimiCodingPlanBaseURL 是 Kimi Code 会员订阅（coding plan）OpenAI 兼容端点。
	KimiCodingPlanBaseURL = "https://api.kimi.com/coding/v1"
	// MinimaxPaygBaseURL 是 MiniMax 开放平台按量付费 OpenAI 兼容端点（国内站）。
	// 国际站为 https://api.minimax.io/v1，Key 与站点必须匹配。
	MinimaxPaygBaseURL = "https://api.minimax.cn/v1"
	// MinimaxMPlanBaseURL 是 MiniMax M Plan 订阅端点：主机与按量相同，
	// 但必须使用订阅专属 Key（sk-cp-），计费走订阅额度而非按量余额。
	MinimaxMPlanBaseURL = "https://api.minimax.cn/v1"
	// BaiduPaygBaseURL 是百度千帆按量付费的 OpenAI 兼容端点。
	BaiduPaygBaseURL = "https://qianfan.baidubce.com/v2"
	// BaiduTokenPlanBaseURL 是百度千帆 Token Plan 企业版的 OpenAI 兼容端点。
	// 个人版/ Token 福利包订阅需按控制台提示改为通用 /v2 端点。
	BaiduTokenPlanBaseURL = "https://qianfan.baidubce.com/v2/tokenplan/team"
	// HunyuanPaygBaseURL 是腾讯云 TokenHub 按量付费的 OpenAI 兼容端点（广州）。
	// 新加坡站为 https://tokenhub-intl.tencentmaas.com/v1，Key 与站点必须匹配。
	HunyuanPaygBaseURL = "https://tokenhub.tencentmaas.com/v1"
	// HunyuanTokenPlanBaseURL 是腾讯云 Token Plan（通用 / Hy）订阅的 OpenAI 兼容端点。
	// 通用与 Hy 套餐共用同一个 sk-tp- Key，但与按量 Key 不通用。
	HunyuanTokenPlanBaseURL = "https://tokenhub.tencentmaas.com/plan/v3"
	// AnthropicPaygBaseURL 是 Anthropic 官方 Messages API（按量付费）端点。
	// 协议为 Anthropic 原生 /v1/messages，不是 OpenAI 兼容 /v1/chat/completions。
	AnthropicPaygBaseURL = "https://api.anthropic.com/v1"
	// VolcPaygBaseURL 是火山方舟按量付费的标准 OpenAI 兼容端点（华北/北京）。
	// 其他地域需按控制台提示手填 Base URL。与订阅套餐端点不通用。
	VolcPaygBaseURL = "https://ark.cn-beijing.volces.com/api/v3"
	// SiliconflowPaygBaseURL 是硅基流动按量付费的 OpenAI 兼容端点。
	SiliconflowPaygBaseURL = "https://api.siliconflow.cn/v1"
	// GeminiPaygBaseURL 是 Google Gemini 开放平台的 OpenAI 兼容端点。
	GeminiPaygBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	// XaiPaygBaseURL 是 xAI Grok 开放平台按量付费的 OpenAI 兼容端点。
	XaiPaygBaseURL = "https://api.x.ai/v1"
	// OpenrouterPaygBaseURL 是 OpenRouter 聚合网关的 OpenAI 兼容端点。
	OpenrouterPaygBaseURL = "https://openrouter.ai/api/v1"
	// XiaomiMimoPaygBaseURL 是小米 MiMo 开放平台按量付费的 OpenAI 兼容端点。
	// Token Plan 订阅端点为 https://token-plan-cn.xiaomimimo.com/v1（需手填并换 tp-/ttp- Key）。
	XiaomiMimoPaygBaseURL = "https://api.xiaomimimo.com/v1"
)

// DefaultBaseURL returns the preset endpoint for plan-backed provider types.
// Empty string means the type has no preset and base_url must be supplied.
func DefaultBaseURL(t ProviderType) string {
	switch t {
	case ProviderTypeVolcAgentPlan:
		return VolcAgentPlanBaseURL
	case ProviderTypeVolcCodingPlan:
		return VolcCodingPlanBaseURL
	case ProviderTypeAliyunTokenPlan:
		return AliyunTokenPlanBaseURL
	case ProviderTypeAliyunCodingPlan:
		return AliyunCodingPlanBaseURL
	case ProviderTypeAliyunPayg:
		return AliyunPaygBaseURL
	case ProviderTypeGlmPayg:
		return GlmPaygBaseURL
	case ProviderTypeGlmCodingPlan:
		return GlmCodingPlanBaseURL
	case ProviderTypeKimiPayg:
		return KimiPaygBaseURL
	case ProviderTypeKimiCodingPlan:
		return KimiCodingPlanBaseURL
	case ProviderTypeMinimaxPayg:
		return MinimaxPaygBaseURL
	case ProviderTypeMinimaxMPlan:
		return MinimaxMPlanBaseURL
	case ProviderTypeBaiduPayg:
		return BaiduPaygBaseURL
	case ProviderTypeBaiduTokenPlan:
		return BaiduTokenPlanBaseURL
	case ProviderTypeHunyuanPayg:
		return HunyuanPaygBaseURL
	case ProviderTypeHunyuanTokenPlan:
		return HunyuanTokenPlanBaseURL
	case ProviderTypeAnthropicPayg:
		return AnthropicPaygBaseURL
	case ProviderTypeVolcPayg:
		return VolcPaygBaseURL
	case ProviderTypeSiliconflowPayg:
		return SiliconflowPaygBaseURL
	case ProviderTypeGeminiPayg:
		return GeminiPaygBaseURL
	case ProviderTypeXaiPayg:
		return XaiPaygBaseURL
	case ProviderTypeOpenrouterPayg:
		return OpenrouterPaygBaseURL
	case ProviderTypeXiaomiMimoPayg:
		return XiaomiMimoPaygBaseURL
	default:
		return ""
	}
}

// HealthStatus represents Provider health state.
type HealthStatus string

const (
	HealthUnknown   HealthStatus = "unknown"
	HealthHealthy   HealthStatus = "healthy"
	HealthUnhealthy HealthStatus = "unhealthy"
	HealthDegraded  HealthStatus = "degraded"
)

// CircuitState for the circuit breaker.
type CircuitState int

const (
	CircuitClosed   CircuitState = iota // normal
	CircuitOpen                         // fast-fail
	CircuitHalfOpen                     // probing
)

func (s CircuitState) String() string {
	return []string{"CLOSED", "OPEN", "HALF_OPEN"}[s]
}

// ProviderConfig is the domain-level provider configuration.
type ProviderConfig struct {
	ID           string       `json:"id"`
	TenantID     string       `json:"tenant_id"`
	Name         string       `json:"name"`
	ProviderType ProviderType `json:"provider_type"`
	BaseURL      string       `json:"base_url"`
	Description  string       `json:"description,omitempty"`
	Enabled      bool         `json:"enabled"`
	// EncryptedSecret is the encrypted API key / credential.
	EncryptedSecret string `json:"-"` // never serialized
	// Config holds provider-specific options (JSON).
	Config map[string]any `json:"config,omitempty"`
	// Runtime state
	HealthStatus HealthStatus `json:"health_status"`
	LastHealthAt time.Time    `json:"last_health_check_at,omitempty"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// Model represents a model available through a provider.
type Model struct {
	ID            string   `json:"id"` // composite: provider_id/external_id
	ProviderID    string   `json:"provider_id"`
	ExternalID    string   `json:"external_id"`
	DisplayName   string   `json:"display_name"`
	ContextWindow int      `json:"context_window"`
	Capabilities  []string `json:"capabilities"`
	Enabled       bool     `json:"enabled"`
}

// ResponseFormat 透传 OpenAI 兼容的 response_format（Phase 08：质量引擎的 Schema 验证依据）。
type ResponseFormat struct {
	Type       string         `json:"type"` // text | json_object | json_schema
	JSONSchema map[string]any `json:"json_schema,omitempty"`
}

// ProviderRequest is the unified request sent to any provider adapter.
type ProviderRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature *float64  `json:"temperature,omitempty"`
	TopP        *float64  `json:"top_p,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
	// DisableThinking 要求推理模型跳过 <think> 阶段（Ollama 的 think:false）。
	// 仅在小 token 预算且模型声明 reasoning 能力时由应用层开启（TASK-EMPTY-OUTPUT）。
	DisableThinking bool `json:"disable_thinking,omitempty"`
	// Reasoning 标记目标模型声明了 supports_reasoning 能力。
	// 云适配器据此对推理模型默认发送 thinking:{"type":"disabled"}，
	// 避免大预算下思考阶段吃满 max_tokens 导致 content 为空（火山方舟/DeepSeek V3.1+）；
	// 百炼 Token Plan 适配器会改写为 enable_thinking:false。
	Reasoning      bool            `json:"reasoning,omitempty"`
	Stream         bool            `json:"stream,omitempty"`
	Tools          []Tool          `json:"tools,omitempty"`
	ToolChoice     any             `json:"tool_choice,omitempty"`
	ResponseFormat *ResponseFormat `json:"response_format,omitempty"`
}

// Message is a chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Name    string `json:"name,omitempty"`
}

// Tool represents a function/tool definition.
type Tool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Parameters  any    `json:"parameters,omitempty"`
	} `json:"function"`
}

// ProviderResult is the unified response from any provider.
type ProviderResult struct {
	Content         string         `json:"content"`
	FinishReason    string         `json:"finish_reason"`
	InputTokens     int            `json:"input_tokens"`
	OutputTokens    int            `json:"output_tokens"`
	TotalTokens     int            `json:"total_tokens"`
	CachedTokens    int            `json:"cached_tokens,omitempty"` // 缓存命中输入 Token，input_tokens 的子集
	TokenPrecision  string         `json:"token_precision"`         // PRECISE_PROVIDER / PRECISE_TOKENIZER / ESTIMATED
	ProviderRawResp map[string]any `json:"provider_raw,omitempty"`
	LatencyMs       int64          `json:"latency_ms"`
}

// StreamChunk is a single SSE-style chunk from streaming response.
type StreamChunk struct {
	Delta        string         `json:"delta"`
	FinishReason string         `json:"finish_reason,omitempty"`
	InputTokens  int            `json:"input_tokens,omitempty"` // sent in final chunk
	OutputTokens int            `json:"output_tokens,omitempty"`
	CachedTokens int            `json:"cached_tokens,omitempty"`
	Final        bool           `json:"final"`
	ProviderRaw  map[string]any `json:"provider_raw,omitempty"`
}

// SendStreamChunk sends a chunk while honoring context cancellation. Adapters
// previously used bare `chunkCh <- ...`; if a client disconnects and the
// consumer stops draining, a full channel buffer leaves the producer blocked
// forever (goroutine leak). Returning false means ctx was cancelled and the
// caller should stop producing immediately (M-7).
func SendStreamChunk(ctx context.Context, chunkCh chan<- *StreamChunk, chunk *StreamChunk) bool {
	select {
	case chunkCh <- chunk:
		return true
	case <-ctx.Done():
		return false
	}
}

// HealthCheckResult is the result of a Provider health probe.
type HealthCheckResult struct {
	Status          HealthStatus `json:"status"`
	LatencyMs       int64        `json:"latency_ms"`
	Error           string       `json:"error,omitempty"`
	CheckedAt       time.Time    `json:"checked_at"`
	AvailableModels []string     `json:"available_models,omitempty"`
}

// ProviderStatusSnapshot is a runtime snapshot for monitoring.
type ProviderStatusSnapshot struct {
	ProviderID          string       `json:"provider_id"`
	ProviderName        string       `json:"provider_name"`
	ProviderType        ProviderType `json:"provider_type"`
	Health              HealthStatus `json:"health"`
	Circuit             CircuitState `json:"circuit"`
	ConsecutiveFailures int          `json:"consecutive_failures"`
	LastError           string       `json:"last_error,omitempty"`
	LastCheckAt         time.Time    `json:"last_check_at"`
}

// AdminModel 是 model_registry 的管理视图（含 Provider 摘要与生效价格）。
type AdminModel struct {
	ID               string    `json:"id"`
	TenantID         string    `json:"tenant_id"`
	ProviderID       string    `json:"provider_id"`
	ProviderName     string    `json:"provider_name"`
	ProviderType     string    `json:"provider_type"`
	ExternalModelID  string    `json:"external_model_id"`
	DisplayName      string    `json:"display_name"`
	Enabled          bool      `json:"enabled"`
	ContextWindow    int       `json:"context_window"`
	Capabilities     []string  `json:"capabilities"`
	ModelType        string    `json:"model_type"`
	Status           string    `json:"status"`
	InputPricePer1K  *float64  `json:"input_price_per_1k,omitempty"`
	OutputPricePer1K *float64  `json:"output_price_per_1k,omitempty"`
	CachedPricePer1K *float64  `json:"cached_price_per_1k,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	// DeletedAt 非空表示已归档（软删除）：历史引用保留，数据面不可见。
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}
