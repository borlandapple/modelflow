package types

import "time"

// 内置规则 ID（会出现在优化结果的 applied_rules 中）。
const (
	RuleWhitespace      = "rule-whitespace"
	RuleDeduplicate     = "rule-deduplicate"
	RuleSystemTrim      = "rule-system-trim"
	RuleHistoryCompress = "rule-history-compress"
)

// 默认规则参数。
const (
	DefaultRuleVersion         = "rule-v1"
	DefaultKeepRecentMessages  = 6
	DefaultMinSizeRatio        = 0.6
	DefaultHistoryMaxRunes     = 400
	DefaultHistoryMaxLineRunes = 160
	DefaultMinSavingsTokens    = 0

	// 智能优化默认参数（参考 docs/05-prompt/04-Prompt智能优化器设计.md）。
	DefaultIntelligentMode                  = "balanced"
	DefaultIntelligentTriggerTokens   int64 = 500
	DefaultIntelligentMaxInputTokens        = 12000
	DefaultIntelligentMaxOutputTokens       = 6000
	DefaultIntelligentTimeoutMs             = 15000
	DefaultIntelligentTemp                  = 0.1
)

// RuleConfig 是规则优化器的配置（可由 system_configs 覆盖）。
type RuleConfig struct {
	Version   string    `json:"version"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	// EnabledRules 为空表示全部内置规则开启。
	EnabledRules []string `json:"enabled_rules"`
	// OptimizeSystem 默认 false：System Prompt 整体受保护。
	OptimizeSystem bool `json:"optimize_system"`
	// RemoveSystemExamples 显式允许删除 System 中「示例」代码块（默认 false）。
	RemoveSystemExamples bool `json:"remove_system_examples"`
	// CompressHistory 默认 false：历史消息默认不改写。
	CompressHistory bool `json:"compress_history"`
	// KeepRecentMessages 历史压缩保留的最近消息条数。
	KeepRecentMessages int `json:"keep_recent_messages"`
	// HistoryMaxRunes 单条被压缩历史消息的最大字符数。
	HistoryMaxRunes int `json:"history_max_runes"`
	// HistoryMaxLineRunes 单行最大字符数（超过则截断）。
	HistoryMaxLineRunes int `json:"history_max_line_runes"`
	// ProtectedKeywords 额外保护关键词。
	ProtectedKeywords []string `json:"protected_keywords"`
	// SystemWhitelistKeywords 命中的 System 行永不删除。
	SystemWhitelistKeywords []string `json:"system_whitelist_keywords"`
	// SystemBlacklistKeywords 命中的 System 行（且不含保护片段）会被删除。
	SystemBlacklistKeywords []string `json:"system_blacklist_keywords"`
	// MinSizeRatio 优化后长度不得低于原长度的比例。
	MinSizeRatio float64 `json:"min_size_ratio"`
	// MinSavingsTokens 最小节省 Token 数（不足则放弃优化）。
	MinSavingsTokens int `json:"min_savings_tokens"`
	// IntelligentOptimize 智能优化总开关（默认 false；显式开启才会在规则优化后尝试 LLM 优化）。
	IntelligentOptimize bool `json:"intelligent_optimize"`
	// IntelligentMode 默认智能优化模式（conservative / balanced / aggressive）。
	IntelligentMode string `json:"intelligent_mode"`
	// IntelligentTriggerTokens 触发智能优化的最小 Token 数（Prompt 过长才值得调用模型）。
	IntelligentTriggerTokens int64 `json:"intelligent_trigger_tokens"`
	// IntelligentMaxInputTokens 智能优化最大输入 Token（防止优化器本身消耗过多）。
	IntelligentMaxInputTokens int `json:"intelligent_max_input_tokens"`
	// IntelligentMaxOutputTokens 智能优化最大输出 Token。
	IntelligentMaxOutputTokens int `json:"intelligent_max_output_tokens"`
	// IntelligentTimeoutMs 智能优化调用超时毫秒数。
	IntelligentTimeoutMs int `json:"intelligent_timeout_ms"`
	// IntelligentTemp 优化器 Temperature（越低越稳，默认 0.1）。
	IntelligentTemp float64 `json:"intelligent_temp"`
	// IntelligentModelHint 建议使用的优化模型（空字符串表示使用唯一健康 Provider）。
	IntelligentModelHint string `json:"intelligent_model_hint"`
}

// DefaultRuleConfig 返回内置默认配置。
func DefaultRuleConfig() RuleConfig {
	return RuleConfig{
		Version:                    DefaultRuleVersion,
		KeepRecentMessages:         DefaultKeepRecentMessages,
		HistoryMaxRunes:            DefaultHistoryMaxRunes,
		HistoryMaxLineRunes:        DefaultHistoryMaxLineRunes,
		MinSizeRatio:               DefaultMinSizeRatio,
		MinSavingsTokens:           DefaultMinSavingsTokens,
		IntelligentMode:            DefaultIntelligentMode,
		IntelligentTriggerTokens:   DefaultIntelligentTriggerTokens,
		IntelligentMaxInputTokens:  DefaultIntelligentMaxInputTokens,
		IntelligentMaxOutputTokens: DefaultIntelligentMaxOutputTokens,
		IntelligentTimeoutMs:       DefaultIntelligentTimeoutMs,
		IntelligentTemp:            DefaultIntelligentTemp,
	}
}

// WithDefaults 补齐零值字段。
func (c RuleConfig) WithDefaults() RuleConfig {
	d := DefaultRuleConfig()
	if c.Version == "" {
		c.Version = d.Version
	}
	if c.KeepRecentMessages < 2 {
		c.KeepRecentMessages = d.KeepRecentMessages
	}
	if c.HistoryMaxRunes <= 0 {
		c.HistoryMaxRunes = d.HistoryMaxRunes
	}
	if c.HistoryMaxLineRunes <= 0 {
		c.HistoryMaxLineRunes = d.HistoryMaxLineRunes
	}
	if c.MinSizeRatio <= 0 || c.MinSizeRatio > 1 {
		c.MinSizeRatio = d.MinSizeRatio
	}
	if c.MinSavingsTokens < 0 {
		c.MinSavingsTokens = 0
	}
	if c.IntelligentMode == "" {
		c.IntelligentMode = d.IntelligentMode
	}
	if c.IntelligentTriggerTokens <= 0 {
		c.IntelligentTriggerTokens = d.IntelligentTriggerTokens
	}
	if c.IntelligentMaxInputTokens <= 0 {
		c.IntelligentMaxInputTokens = d.IntelligentMaxInputTokens
	}
	if c.IntelligentMaxOutputTokens <= 0 {
		c.IntelligentMaxOutputTokens = d.IntelligentMaxOutputTokens
	}
	if c.IntelligentTimeoutMs <= 0 {
		c.IntelligentTimeoutMs = d.IntelligentTimeoutMs
	}
	if c.IntelligentTemp <= 0 {
		c.IntelligentTemp = d.IntelligentTemp
	}
	return c
}

// RuleEnabled 判断规则是否启用（EnabledRules 为空视为全部启用）。
func (c RuleConfig) RuleEnabled(ruleID string) bool {
	if len(c.EnabledRules) == 0 {
		return true
	}
	for _, id := range c.EnabledRules {
		if id == ruleID {
			return true
		}
	}
	return false
}
