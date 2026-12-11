// Package iface defines the interface between Gateway and Application layers.
// Gateway only depends on these interfaces, not on concrete implementations.
package iface

import (
	"context"
	"time"
)

// ChatService is defined by Gateway and implemented by Application.
// See docs/14-ai-development/tasks/phase-01-Gateway/README.md
type ChatService interface {
	// ChatCompletion executes a non-streaming chat completion.
	ChatCompletion(ctx context.Context, req ChatRequest) (*ChatResponse, error)
	// ChatCompletionStream executes a streaming chat completion.
	// It sends chunks through the channel until done or error, then closes the channel.
	ChatCompletionStream(ctx context.Context, req ChatRequest, chunkCh chan<- *ChatChunk) error
}

// ModelQuerier is defined by Gateway and implemented by the Provider/Model
// Registry module. It backs the OpenAI-compatible /v1/models endpoints (P0-5).
// tenantID is the authenticated principal's tenant; an empty value must never
// be used to fall back to a cross-tenant listing.
type ModelQuerier interface {
	ListModels(ctx context.Context, tenantID string) ([]ModelInfo, error)
	GetModel(ctx context.Context, tenantID, modelID string) (*ModelInfo, error)
}

// AuthContext 是认证主体在请求上下文中的统一表示（JWT 用户或 API Key）。
// 由 AuthVerifier 产出，gateway 中间件注入 ctx，下游 handler/权限判定读取。
type AuthContext struct {
	PrincipalType   string   // "user" (JWT) | "api_key"
	UserID          string   // JWT: 用户 id；api-key: 绑定的 user_id（可空）
	TenantID        string   // 归属租户（数据/账本隔离的唯一来源）
	RoleID          string   // JWT 用户的角色 id
	APIKeyID        string   // api-key 主体专用
	AuthType        string   // "jwt" | "api_key"
	Permissions     []string // 细粒度 RBAC 权限（JWT）
	Capabilities    []string // 数据面粗粒度能力（api-key，如 "chat"）
	IsPlatformAdmin bool     // 拥有通配 "*"，可跨租户
}

// AuthVerifier 解析 Bearer 凭据为 AuthContext。由 Auth 模块实现，gateway 依赖此端口（避免 import 环）。
type AuthVerifier interface {
	// VerifyBearer 接收去掉 "Bearer " 前缀后的原始令牌串：
	// mf_ 前缀按 API Key 校验，否则按 JWT 校验。失败返回 *AppError(UNAUTHORIZED/FORBIDDEN)。
	VerifyBearer(ctx context.Context, rawToken string) (*AuthContext, error)
}

// DenialAuditor 记录认证/授权中间件直接拒绝的请求（401/403）。
// 这些请求不会到达业务 handler，需由 Auth 中间件显式落审计。由 Audit 模块实现。
type DenialAuditor interface {
	RecordDenial(ctx context.Context, method, path, reason, requestID, traceID string, isAPIKey bool)
}

// --- Request / Response types ---

type ChatRequest struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	Temperature    *float64        `json:"temperature,omitempty"`
	TopP           *float64        `json:"top_p,omitempty"`
	MaxTokens      *int            `json:"max_tokens,omitempty"`
	Stream         bool            `json:"stream,omitempty"`
	Tools          []Tool          `json:"tools,omitempty"`
	ToolChoice     any             `json:"tool_choice,omitempty"`
	ResponseFormat *ResponseFormat `json:"response_format,omitempty"`
	StreamOptions  *StreamOptions  `json:"stream_options,omitempty"`
	Metadata       map[string]any  `json:"metadata,omitempty"`
	// Internal fields (not from HTTP request)
	TenantID  string `json:"-"`
	APIKeyID  string `json:"-"`
	RequestID string `json:"-"`
}

// StreamOptions 是 OpenAI 兼容的流式选项。
// IncludeUsage 为 true 时在流末尾输出一个 choices 为空、带 usage 的 chunk。
type StreamOptions struct {
	IncludeUsage bool `json:"include_usage,omitempty"`
}

// ResponseFormat 是 OpenAI 兼容的响应格式约束；json_schema 内层 schema 由质量引擎验证。
type ResponseFormat struct {
	Type       string         `json:"type"` // text | json_object | json_schema
	JSONSchema map[string]any `json:"json_schema,omitempty"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Name    string `json:"name,omitempty"`
}

type Tool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Parameters  any    `json:"parameters,omitempty"`
	} `json:"function"`
}

type ChatResponse struct {
	ID       string   `json:"id"`
	Object   string   `json:"object"`
	Created  int64    `json:"created"`
	Model    string   `json:"model"`
	Choices  []Choice `json:"choices"`
	Usage    Usage    `json:"usage"`
	Warnings []string `json:"modelflow_warnings,omitempty"`
}

type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChunkChoice 是流式 chunk 的选项（OpenAI SSE 协议要求 delta 字段而非 message）。
type ChunkChoice struct {
	Index        int     `json:"index"`
	Delta        Message `json:"delta"`
	FinishReason string  `json:"finish_reason"`
}

type ChatChunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Created int64         `json:"created"`
	Model   string        `json:"model"`
	Choices []ChunkChoice `json:"choices"`
	// Usage 仅在 stream_options.include_usage=true 的最终 chunk 中出现；
	// 用指针 + omitempty 避免普通 chunk 输出 "usage":{...} 干扰 OpenAI 客户端。
	Usage *Usage `json:"usage,omitempty"`
}

// --- Models ---

type ModelInfo struct {
	// ID 是对外暴露的模型名（model_registry.external_model_id），可直接用于
	// /v1/chat/completions 的 model 字段；ExternalID 与 ID 同值，保留旧字段名。
	ID            string    `json:"id"`
	ExternalID    string    `json:"-"`
	ProviderID    string    `json:"-"`
	RegistryID    string    `json:"-"` // model_registry 主键 UUID
	ProviderName  string    `json:"-"`
	DisplayName   string    `json:"name"`
	ContextWindow int       `json:"context_window"`
	Capabilities  []string  `json:"capabilities"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"-"`
}

// (Auth types moved above: AuthContext + AuthVerifier)
