package types

// This file holds the built-in model catalogs for subscription-plan providers
// whose gateways do not implement the OpenAI GET /models endpoint. Without a
// static catalog, "sync models from provider" silently returns zero models for
// those providers even though chat completions work fine.
//
// Source of the Volcengine list: Volcengine Ark docs, "套餐概览 - 支持模型及
// Harness" (agent-plan-personal-plan-overview) and "其他工具" pages, retrieved
// 2026-11-28. Only text-generation models are listed: ModelFlow routes chat
// completions, while embedding / image / video / TTS / ASR models and Harness
// capabilities are out of scope for this gateway. The list is a snapshot —
// Volcengine may add or retire models; operators can still register models
// manually from the console if a newer model is missing here.

// volcPlanCatalog is the documented text-generation model set shared by Ark
// Agent Plan and Coding Plan. Capabilities follow the conservative set used by
// the seeded DeepSeek model (code/tool_call/json_output) so capability-based
// hard filtering does not over-promote a model we have not verified locally.
var volcPlanCatalog = []Model{
	{ID: "ark-code-latest", ExternalID: "ark-code-latest", DisplayName: "ark-code-latest (套餐 Auto)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "doubao-seed-2.0-mini", ExternalID: "doubao-seed-2.0-mini", DisplayName: "Doubao Seed 2.0 Mini (火山套餐)", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "doubao-seed-2.1-lite", ExternalID: "doubao-seed-2.1-lite", DisplayName: "Doubao Seed 2.1 Lite (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "doubao-seed-2.1-pro", ExternalID: "doubao-seed-2.1-pro", DisplayName: "Doubao Seed 2.1 Pro (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "doubao-seed-evolving", ExternalID: "doubao-seed-evolving", DisplayName: "Doubao Seed Evolving (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-flash", ExternalID: "deepseek-v4-flash", DisplayName: "DeepSeek V4 Flash (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-pro", ExternalID: "deepseek-v4-pro", DisplayName: "DeepSeek V4 Pro (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4.1-flash", ExternalID: "deepseek-v4.1-flash", DisplayName: "DeepSeek V4.1 Flash (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4.1-flash-economy", ExternalID: "deepseek-v4.1-flash-economy", DisplayName: "DeepSeek V4.1 Flash Economy (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.4", ExternalID: "glm-5.4", DisplayName: "GLM 5.4 (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3", ExternalID: "glm-5.3", DisplayName: "GLM 5.3 / glm-latest (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3-flash", ExternalID: "glm-5.3-flash", DisplayName: "GLM 5.3 Flash (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "kimi-k2.8-preview", ExternalID: "kimi-k2.8-preview", DisplayName: "Kimi K2.8 Preview (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "kimi-k3.1-pro", ExternalID: "kimi-k3.1-pro", DisplayName: "Kimi K3.1 Pro (火山套餐)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "kimi-k3", ExternalID: "kimi-k3", DisplayName: "Kimi K3 (火山套餐，即将下线)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

// VolcPlanModels returns a defensive copy of the built-in Ark subscription
// model catalog. Callers may mutate the returned slice without affecting the
// shared catalog.
func VolcPlanModels() []Model {
	out := make([]Model, len(volcPlanCatalog))
	for i, m := range volcPlanCatalog {
		out[i] = m
		out[i].Capabilities = append([]string(nil), m.Capabilities...)
	}
	return out
}

// glmPaygCatalog / glmCodingPlanCatalog are built-in text/chat model catalogs
// for Zhipu GLM. Source: docs.bigmodel.cn "模型概览" and "如何切换模型",
// retrieved 2026-11-30. Only text/chat models that can serve chat completions
// are listed — embedding / image / video / ASR / TTS models are out of scope.
// GLM-5.4 is intentionally absent from the pay-as-you-go catalog: the docs
// state its standard API opens only after the security review, while it is
// already fully available to GLM Coding Plan subscribers.
var glmPaygCatalog = []Model{
	{ID: "glm-5.3", ExternalID: "glm-5.3", DisplayName: "GLM 5.3", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3-flash", ExternalID: "glm-5.3-flash", DisplayName: "GLM 5.3 Flash", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.2", ExternalID: "glm-5.2", DisplayName: "GLM 5.2", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.1", ExternalID: "glm-5.1", DisplayName: "GLM 5.1", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5", ExternalID: "glm-5", DisplayName: "GLM 5", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5-turbo", ExternalID: "glm-5-turbo", DisplayName: "GLM 5 Turbo", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-4.7", ExternalID: "glm-4.7", DisplayName: "GLM 4.7", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-4.7-flash", ExternalID: "glm-4.7-flash", DisplayName: "GLM 4.7 Flash (免费)", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-4.6", ExternalID: "glm-4.6", DisplayName: "GLM 4.6", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-4.5-air", ExternalID: "glm-4.5-air", DisplayName: "GLM 4.5 Air", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-4.5", ExternalID: "glm-4.5", DisplayName: "GLM 4.5", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-4.5-flash", ExternalID: "glm-4.5-flash", DisplayName: "GLM 4.5 Flash (免费)", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-4-long", ExternalID: "glm-4-long", DisplayName: "GLM 4 Long", ContextWindow: 1048576, Capabilities: []string{"chat", "json_output"}, Enabled: true},
}

var glmCodingPlanCatalog = []Model{
	{ID: "glm-5.4", ExternalID: "glm-5.4", DisplayName: "GLM 5.4 (Coding Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3", ExternalID: "glm-5.3", DisplayName: "GLM 5.3 (Coding Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3-flash", ExternalID: "glm-5.3-flash", DisplayName: "GLM 5.3 Flash (Coding Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

// GlmPaygModels returns a defensive copy of the built-in GLM standard-API
// (pay-as-you-go) chat model catalog.
func GlmPaygModels() []Model { return copyCatalog(glmPaygCatalog) }

// GlmCodingPlanModels returns a defensive copy of the built-in GLM Coding
// Plan chat model catalog.
func GlmCodingPlanModels() []Model { return copyCatalog(glmCodingPlanCatalog) }

func copyCatalog(src []Model) []Model {
	out := make([]Model, len(src))
	for i, m := range src {
		out[i] = m
		out[i].Capabilities = append([]string(nil), m.Capabilities...)
	}
	return out
}

// kimiPaygCatalog / kimiCodingPlanCatalog are built-in chat model catalogs for
// Kimi. Source: platform.kimi.com docs (模型参数参考 / 快速开始) and Kimi Code
// configuration notes, retrieved 2026-11-30. K3-series models use a 1M context
// and fixed temperature/top_p; Kimi Code subscription uses unprefixed IDs.
var kimiPaygCatalog = []Model{
	{ID: "kimi-k3.1-pro", ExternalID: "kimi-k3.1-pro", DisplayName: "Kimi K3.1 Pro", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "kimi-k3.1-pro-highspeed", ExternalID: "kimi-k3.1-pro-highspeed", DisplayName: "Kimi K3.1 Pro 高速版", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "kimi-k3", ExternalID: "kimi-k3", DisplayName: "Kimi K3", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "kimi-k2.7-code", ExternalID: "kimi-k2.7-code", DisplayName: "Kimi K2.7 Code", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "kimi-k2.7-code-highspeed", ExternalID: "kimi-k2.7-code-highspeed", DisplayName: "Kimi K2.7 Code 高速版", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "kimi-k2.6", ExternalID: "kimi-k2.6", DisplayName: "Kimi K2.6", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

var kimiCodingPlanCatalog = []Model{
	{ID: "k3.1-pro", ExternalID: "k3.1-pro", DisplayName: "Kimi K3.1 Pro (Code 会员)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "k3.1-pro-highspeed", ExternalID: "k3.1-pro-highspeed", DisplayName: "Kimi K3.1 Pro 高速版 (Code 会员)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
}

// minimaxPaygCatalog / minimaxMPlanCatalog are built-in chat model catalogs for
// MiniMax. Source: platform.minimax.cn chat-completions docs and M Plan notes,
// retrieved 2026-11-30. MiniMax-M3.1-Flash is the recommended main model (1M
// context, forced thinking); only text/chat models are listed.
var minimaxPaygCatalog = []Model{
	{ID: "MiniMax-M3.1-Flash", ExternalID: "MiniMax-M3.1-Flash", DisplayName: "MiniMax M3.1 Flash", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "MiniMax-M3", ExternalID: "MiniMax-M3", DisplayName: "MiniMax M3", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "MiniMax-M2.7", ExternalID: "MiniMax-M2.7", DisplayName: "MiniMax M2.7", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "MiniMax-M2.7-highspeed", ExternalID: "MiniMax-M2.7-highspeed", DisplayName: "MiniMax M2.7 高速版", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "MiniMax-M2.5", ExternalID: "MiniMax-M2.5", DisplayName: "MiniMax M2.5", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "MiniMax-M2.5-highspeed", ExternalID: "MiniMax-M2.5-highspeed", DisplayName: "MiniMax M2.5 高速版", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

var minimaxMPlanCatalog = []Model{
	{ID: "MiniMax-M3.1-Flash", ExternalID: "MiniMax-M3.1-Flash", DisplayName: "MiniMax M3.1 Flash (M Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "MiniMax-M3", ExternalID: "MiniMax-M3", DisplayName: "MiniMax M3 (M Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

// KimiPaygModels returns a defensive copy of the Kimi standard-API model catalog.
func KimiPaygModels() []Model { return copyCatalog(kimiPaygCatalog) }

// KimiCodingPlanModels returns a defensive copy of the Kimi Code subscription catalog.
func KimiCodingPlanModels() []Model { return copyCatalog(kimiCodingPlanCatalog) }

// MinimaxPaygModels returns a defensive copy of the MiniMax standard-API catalog.
func MinimaxPaygModels() []Model { return copyCatalog(minimaxPaygCatalog) }

// MinimaxMPlanModels returns a defensive copy of the MiniMax M Plan catalog.
func MinimaxMPlanModels() []Model { return copyCatalog(minimaxMPlanCatalog) }

// baiduPaygCatalog / baiduTokenPlanCatalog are built-in chat model catalogs for
// Baidu Qianfan. Sources: Qianfan "模型列表" / "OpenAI SDK兼容介绍" and
// "Token Plan 企业版 - 模型范围", retrieved 2026-11-30. Only text/chat models
// that can serve chat completions are listed; embedding / image / video / OCR
// tools are out of scope. Models that only support enabling thinking are kept
// in the catalog; the Baidu adapter adjusts the thinking parameters for them.
var baiduPaygCatalog = []Model{
	{ID: "ernie-5.5-flash-preview", ExternalID: "ernie-5.5-flash-preview", DisplayName: "ERNIE 5.5 Flash Preview", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "ernie-light-dt-1.0", ExternalID: "ernie-light-dt-1.0", DisplayName: "ERNIE Light DT 1.0", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4.1-flash-1017", ExternalID: "deepseek-v4.1-flash-1017", DisplayName: "DeepSeek V4.1 Flash 1017", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "deepseek-v4-pro-0813", ExternalID: "deepseek-v4-pro-0813", DisplayName: "DeepSeek V4 Pro 0813", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-pro", ExternalID: "deepseek-v4-pro", DisplayName: "DeepSeek V4 Pro", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-flash-0731", ExternalID: "deepseek-v4-flash-0731", DisplayName: "DeepSeek V4 Flash 0731", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-flash", ExternalID: "deepseek-v4-flash", DisplayName: "DeepSeek V4 Flash", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v3.2", ExternalID: "deepseek-v3.2", DisplayName: "DeepSeek V3.2", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3", ExternalID: "glm-5.3", DisplayName: "GLM 5.3 (千帆)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3-flash", ExternalID: "glm-5.3-flash", DisplayName: "GLM 5.3 Flash (千帆)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.2", ExternalID: "glm-5.2", DisplayName: "GLM 5.2 (千帆)", ContextWindow: 512000, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.1", ExternalID: "glm-5.1", DisplayName: "GLM 5.1 (千帆)", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5", ExternalID: "glm-5", DisplayName: "GLM 5 (千帆)", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "kimi-k2.6", ExternalID: "kimi-k2.6", DisplayName: "Kimi K2.6 (千帆)", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "mimo-v2.5", ExternalID: "mimo-v2.5", DisplayName: "MiMo V2.5 (千帆)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

var baiduTokenPlanCatalog = []Model{
	{ID: "ernie-5.5-flash-preview", ExternalID: "ernie-5.5-flash-preview", DisplayName: "ERNIE 5.5 Flash Preview (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "ernie-light-dt-1.0", ExternalID: "ernie-light-dt-1.0", DisplayName: "ERNIE Light DT 1.0 (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4.1-flash-1017", ExternalID: "deepseek-v4.1-flash-1017", DisplayName: "DeepSeek V4.1 Flash 1017 (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "deepseek-v4.1-flash", ExternalID: "deepseek-v4.1-flash", DisplayName: "DeepSeek V4.1 Flash (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-pro", ExternalID: "deepseek-v4-pro", DisplayName: "DeepSeek V4 Pro (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-pro-0813", ExternalID: "deepseek-v4-pro-0813", DisplayName: "DeepSeek V4 Pro 0813 (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v4-flash-0731", ExternalID: "deepseek-v4-flash-0731", DisplayName: "DeepSeek V4 Flash 0731 (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-v3.2", ExternalID: "deepseek-v3.2", DisplayName: "DeepSeek V3.2 (Token Plan)", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3", ExternalID: "glm-5.3", DisplayName: "GLM 5.3 (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.3-flash", ExternalID: "glm-5.3-flash", DisplayName: "GLM 5.3 Flash (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.2", ExternalID: "glm-5.2", DisplayName: "GLM 5.2 (Token Plan)", ContextWindow: 512000, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "glm-5.1", ExternalID: "glm-5.1", DisplayName: "GLM 5.1 (Token Plan)", ContextWindow: 204800, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

// hunyuanPaygCatalog / hunyuanTokenPlanCatalog are built-in chat model catalogs
// for Tencent Hunyuan on TokenHub. Sources: TokenHub "API 使用说明" / "模型列表"
// and "Token Plan 个人版套餐概览", retrieved 2026-11-30. Only Hunyuan-authored
// chat models plus the Token Plan Auto router are listed here; third-party
// models reachable with the same TokenHub Key can be registered manually via
// the generic openai_compatible provider type.
var hunyuanPaygCatalog = []Model{
	{ID: "hy4-flash", ExternalID: "hy4-flash", DisplayName: "混元 Hy4 Flash", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "hy4", ExternalID: "hy4", DisplayName: "混元 Hy4", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "hy3", ExternalID: "hy3", DisplayName: "混元 Hy3", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "hunyuan-role-latest", ExternalID: "hunyuan-role-latest", DisplayName: "混元 Role Latest", ContextWindow: 32768, Capabilities: []string{"chat", "json_output"}, Enabled: true},
	{ID: "hy-role", ExternalID: "hy-role", DisplayName: "混元 Role", ContextWindow: 32768, Capabilities: []string{"chat", "json_output"}, Enabled: true},
	{ID: "hy-mt3-pro", ExternalID: "hy-mt3-pro", DisplayName: "混元翻译 Pro", ContextWindow: 8192, Capabilities: []string{"chat", "json_output"}, Enabled: true},
	{ID: "hy-mt3-plus", ExternalID: "hy-mt3-plus", DisplayName: "混元翻译 Plus", ContextWindow: 8192, Capabilities: []string{"chat", "json_output"}, Enabled: true},
	{ID: "hy-mt3-lite", ExternalID: "hy-mt3-lite", DisplayName: "混元翻译 Lite", ContextWindow: 8192, Capabilities: []string{"chat", "json_output"}, Enabled: true},
}

var hunyuanTokenPlanCatalog = []Model{
	{ID: "hy4-flash", ExternalID: "hy4-flash", DisplayName: "混元 Hy4 Flash (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "hy4", ExternalID: "hy4", DisplayName: "混元 Hy4 (Token Plan)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "hy3", ExternalID: "hy3", DisplayName: "混元 Hy3 (Token Plan)", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "tc-code-latest", ExternalID: "tc-code-latest", DisplayName: "Token Plan Auto 路由", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

// BaiduPaygModels returns a defensive copy of the Qianfan standard-API catalog.
func BaiduPaygModels() []Model { return copyCatalog(baiduPaygCatalog) }

// BaiduTokenPlanModels returns a defensive copy of the Qianfan Token Plan catalog.
func BaiduTokenPlanModels() []Model { return copyCatalog(baiduTokenPlanCatalog) }

// HunyuanPaygModels returns a defensive copy of the Hunyuan TokenHub pay-as-you-go catalog.
func HunyuanPaygModels() []Model { return copyCatalog(hunyuanPaygCatalog) }

// HunyuanTokenPlanModels returns a defensive copy of the Hunyuan Token Plan catalog.
func HunyuanTokenPlanModels() []Model { return copyCatalog(hunyuanTokenPlanCatalog) }

// anthropicPaygCatalog is the built-in chat model catalog for Anthropic's
// official Messages API. Source: platform.claude.com model overview / pricing
// and deprecation pages, retrieved 2026-11-30. Only text/chat models that can
// serve POST /v1/messages are listed. claude-sonnet-4-5-20250929 is excluded
// because its scheduled retirement is 2026-11-30. The live GET /v1/models
// endpoint is authoritative; this catalog is the offline fallback used when
// that endpoint is unavailable (e.g. newly created keys with limited scopes).
var anthropicPaygCatalog = []Model{
	{ID: "claude-haiku-5-5", ExternalID: "claude-haiku-5-5", DisplayName: "Claude Haiku 5.5", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "claude-sonnet-5-5", ExternalID: "claude-sonnet-5-5", DisplayName: "Claude Sonnet 5.5", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "claude-opus-5-5", ExternalID: "claude-opus-5-5", DisplayName: "Claude Opus 5.5", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-fable-5-2", ExternalID: "claude-fable-5-2", DisplayName: "Claude Fable 5.2", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-mythos-5-2", ExternalID: "claude-mythos-5-2", DisplayName: "Claude Mythos 5.2 (需验证资格)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-fable-5-1", ExternalID: "claude-fable-5-1", DisplayName: "Claude Fable 5.1", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-mythos-5-1", ExternalID: "claude-mythos-5-1", DisplayName: "Claude Mythos 5.1 (需验证资格)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-opus-5", ExternalID: "claude-opus-5", DisplayName: "Claude Opus 5", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-sonnet-5", ExternalID: "claude-sonnet-5", DisplayName: "Claude Sonnet 5", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "claude-fable-5", ExternalID: "claude-fable-5", DisplayName: "Claude Fable 5", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-mythos-5", ExternalID: "claude-mythos-5", DisplayName: "Claude Mythos 5 (需验证资格)", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-opus-4-8", ExternalID: "claude-opus-4-8", DisplayName: "Claude Opus 4.8", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-opus-4-7", ExternalID: "claude-opus-4-7", DisplayName: "Claude Opus 4.7", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-sonnet-4-6", ExternalID: "claude-sonnet-4-6", DisplayName: "Claude Sonnet 4.6", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "claude-opus-4-6", ExternalID: "claude-opus-4-6", DisplayName: "Claude Opus 4.6", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-opus-4-5-20251101", ExternalID: "claude-opus-4-5-20251101", DisplayName: "Claude Opus 4.5", ContextWindow: 200000, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "claude-haiku-4-5-20251001", ExternalID: "claude-haiku-4-5-20251001", DisplayName: "Claude Haiku 4.5", ContextWindow: 200000, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
}

// AnthropicPaygModels returns a defensive copy of the Anthropic official API
// chat model catalog.
func AnthropicPaygModels() []Model { return copyCatalog(anthropicPaygCatalog) }

// volcPaygCatalog is the built-in chat model catalog for Volcengine Ark standard
// pay-as-you-go (OpenAI-compatible /v3). Source: Ark console model list and
// pricing pages, retrieved 2026-11-30. IDs may be versioned/aliased; the live
// GET /v1/models endpoint is authoritative and this catalog is the offline
// fallback used when that endpoint is unavailable.
var volcPaygCatalog = []Model{
	{ID: "doubao-seed-2-1-pro-260915", ExternalID: "doubao-seed-2-1-pro-260915", DisplayName: "豆包 Seed 2.1 Pro", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "doubao-seed-2-0-flash", ExternalID: "doubao-seed-2-0-flash", DisplayName: "豆包 Seed 2.0 Flash", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "doubao-seed-2-0-lite", ExternalID: "doubao-seed-2-0-lite", DisplayName: "豆包 Seed 2.0 Lite", ContextWindow: 262144, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "doubao-seed-2-0-mini", ExternalID: "doubao-seed-2-0-mini", DisplayName: "豆包 Seed 2.0 Mini", ContextWindow: 262144, Capabilities: []string{"chat", "json_output"}, Enabled: true},
	{ID: "deepseek-v3.2", ExternalID: "deepseek-v3.2", DisplayName: "DeepSeek V3.2（方舟托管）", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output", "supports_reasoning"}, Enabled: true},
}

// siliconflowPaygCatalog is the built-in chat model catalog for SiliconFlow
// pay-as-you-go. Source: SiliconFlow model list docs, retrieved 2026-11-30.
// Only widely available OpenAI-compatible chat models are listed; the platform
// exposes many more and GET /v1/models remains authoritative.
var siliconflowPaygCatalog = []Model{
	{ID: "Qwen/Qwen3-8B", ExternalID: "Qwen/Qwen3-8B", DisplayName: "Qwen3 8B", ContextWindow: 32768, Capabilities: []string{"chat", "code", "json_output", "supports_reasoning"}, Enabled: true},
	{ID: "Qwen/Qwen3-32B", ExternalID: "Qwen/Qwen3-32B", DisplayName: "Qwen3 32B", ContextWindow: 32768, Capabilities: []string{"chat", "code", "tool_call", "json_output", "supports_reasoning"}, Enabled: true},
	{ID: "Qwen/Qwen2.5-72B-Instruct", ExternalID: "Qwen/Qwen2.5-72B-Instruct", DisplayName: "Qwen2.5 72B Instruct", ContextWindow: 32768, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-ai/DeepSeek-V3", ExternalID: "deepseek-ai/DeepSeek-V3", DisplayName: "DeepSeek V3", ContextWindow: 65536, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "deepseek-ai/DeepSeek-R1", ExternalID: "deepseek-ai/DeepSeek-R1", DisplayName: "DeepSeek R1", ContextWindow: 65536, Capabilities: []string{"chat", "code", "tool_call", "json_output", "supports_reasoning"}, Enabled: true},
	{ID: "THUDM/GLM-4-9B-0414", ExternalID: "THUDM/GLM-4-9B-0414", DisplayName: "GLM-4 9B", ContextWindow: 32768, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
}

// geminiPaygCatalog is the built-in chat model catalog for Google Gemini's
// OpenAI-compatible endpoint. Source: Gemini API docs, retrieved 2026-11-30.
var geminiPaygCatalog = []Model{
	{ID: "gemini-2.5-pro", ExternalID: "gemini-2.5-pro", DisplayName: "Gemini 2.5 Pro", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "gemini-2.5-flash", ExternalID: "gemini-2.5-flash", DisplayName: "Gemini 2.5 Flash", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "gemini-2.5-flash-lite", ExternalID: "gemini-2.5-flash-lite", DisplayName: "Gemini 2.5 Flash Lite", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "json_output", "vision"}, Enabled: true},
}

// xaiPaygCatalog is the built-in chat model catalog for xAI Grok's
// OpenAI-compatible endpoint. Source: xAI API docs, retrieved 2026-11-30.
var xaiPaygCatalog = []Model{
	{ID: "grok-4", ExternalID: "grok-4", DisplayName: "Grok 4", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output", "supports_reasoning"}, Enabled: true},
	{ID: "grok-4-fast-reasoning", ExternalID: "grok-4-fast-reasoning", DisplayName: "Grok 4 Fast Reasoning", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output", "supports_reasoning"}, Enabled: true},
	{ID: "grok-3", ExternalID: "grok-3", DisplayName: "Grok 3", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "grok-3-mini", ExternalID: "grok-3-mini", DisplayName: "Grok 3 Mini", ContextWindow: 131072, Capabilities: []string{"chat", "code", "json_output", "supports_reasoning"}, Enabled: true},
}

// openrouterPaygCatalog is a small built-in fallback catalog for OpenRouter.
// OpenRouter proxies hundreds of models and its GET /v1/models is authoritative;
// these entries only guarantee a usable health-probe selection offline.
var openrouterPaygCatalog = []Model{
	{ID: "openai/gpt-5", ExternalID: "openai/gpt-5", DisplayName: "GPT-5（OpenRouter）", ContextWindow: 400000, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision", "supports_reasoning"}, Enabled: true},
	{ID: "anthropic/claude-sonnet-5", ExternalID: "anthropic/claude-sonnet-5", DisplayName: "Claude Sonnet 5（OpenRouter）", ContextWindow: 200000, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
	{ID: "deepseek/deepseek-chat", ExternalID: "deepseek/deepseek-chat", DisplayName: "DeepSeek Chat（OpenRouter）", ContextWindow: 131072, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "google/gemini-2.5-flash", ExternalID: "google/gemini-2.5-flash", DisplayName: "Gemini 2.5 Flash（OpenRouter）", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "vision"}, Enabled: true},
}

// xiaomiMimoPaygCatalog is the built-in chat model catalog for Xiaomi MiMo's
// OpenAI-compatible endpoint. Source: MiMo open platform API guide, retrieved
// 2026-11-30. Token Plan uses the same model IDs with a different base_url/key.
var xiaomiMimoPaygCatalog = []Model{
	{ID: "mimo-v2.5-pro", ExternalID: "mimo-v2.5-pro", DisplayName: "MiMo V2.5 Pro", ContextWindow: 1048576, Capabilities: []string{"chat", "code", "tool_call", "json_output", "supports_reasoning"}, Enabled: true},
	{ID: "mimo-v2-flash", ExternalID: "mimo-v2-flash", DisplayName: "MiMo V2 Flash", ContextWindow: 65536, Capabilities: []string{"chat", "code", "tool_call", "json_output"}, Enabled: true},
	{ID: "mimo-7b-instruct", ExternalID: "mimo-7b-instruct", DisplayName: "MiMo 7B Instruct", ContextWindow: 32768, Capabilities: []string{"chat", "json_output"}, Enabled: true},
}

// VolcPaygModels returns a defensive copy of the Ark pay-as-you-go catalog.
func VolcPaygModels() []Model { return copyCatalog(volcPaygCatalog) }

// SiliconflowPaygModels returns a defensive copy of the SiliconFlow catalog.
func SiliconflowPaygModels() []Model { return copyCatalog(siliconflowPaygCatalog) }

// GeminiPaygModels returns a defensive copy of the Gemini catalog.
func GeminiPaygModels() []Model { return copyCatalog(geminiPaygCatalog) }

// XaiPaygModels returns a defensive copy of the xAI Grok catalog.
func XaiPaygModels() []Model { return copyCatalog(xaiPaygCatalog) }

// OpenrouterPaygModels returns a defensive copy of the OpenRouter fallback catalog.
func OpenrouterPaygModels() []Model { return copyCatalog(openrouterPaygCatalog) }

// XiaomiMimoPaygModels returns a defensive copy of the Xiaomi MiMo catalog.
func XiaomiMimoPaygModels() []Model { return copyCatalog(xiaomiMimoPaygCatalog) }
