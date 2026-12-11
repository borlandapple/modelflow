package types

import (
	"fmt"
	"strings"
)

// ValidateRuleConfig 校验配置字段，返回首个违规项。
func ValidateRuleConfig(c RuleConfig) error {
	if c.MinSizeRatio < 0.2 || c.MinSizeRatio > 1 {
		return fmt.Errorf("min_size_ratio must be in [0.2, 1.0], got %g", c.MinSizeRatio)
	}
	if c.KeepRecentMessages < 2 || c.KeepRecentMessages > 200 {
		return fmt.Errorf("keep_recent_messages must be in [2, 200], got %d", c.KeepRecentMessages)
	}
	if c.HistoryMaxRunes < 64 || c.HistoryMaxRunes > 40000 {
		return fmt.Errorf("history_max_runes must be in [64, 40000], got %d", c.HistoryMaxRunes)
	}
	if c.HistoryMaxLineRunes < 16 || c.HistoryMaxLineRunes > 4000 {
		return fmt.Errorf("history_max_line_runes must be in [16, 4000], got %d", c.HistoryMaxLineRunes)
	}
	if c.MinSavingsTokens < 0 || c.MinSavingsTokens > 1000000 {
		return fmt.Errorf("min_savings_tokens must be >= 0, got %d", c.MinSavingsTokens)
	}
	switch c.IntelligentMode {
	case "", "conservative", "balanced", "aggressive":
	default:
		return fmt.Errorf("intelligent_mode must be conservative|balanced|aggressive, got %q", c.IntelligentMode)
	}
	if c.IntelligentTriggerTokens < 100 || c.IntelligentTriggerTokens > 10_000_000 {
		return fmt.Errorf("intelligent_trigger_tokens must be in [100, 10_000_000], got %d", c.IntelligentTriggerTokens)
	}
	if c.IntelligentMaxInputTokens < 256 || c.IntelligentMaxInputTokens > 2_000_000 {
		return fmt.Errorf("intelligent_max_input_tokens must be in [256, 2_000_000], got %d", c.IntelligentMaxInputTokens)
	}
	if c.IntelligentMaxOutputTokens < 256 || c.IntelligentMaxOutputTokens > 2_000_000 {
		return fmt.Errorf("intelligent_max_output_tokens must be in [256, 2_000_000], got %d", c.IntelligentMaxOutputTokens)
	}
	if c.IntelligentTimeoutMs < 1000 || c.IntelligentTimeoutMs > 120_000 {
		return fmt.Errorf("intelligent_timeout_ms must be in [1000, 120_000], got %d", c.IntelligentTimeoutMs)
	}
	if c.IntelligentTemp < 0 || c.IntelligentTemp > 2 {
		return fmt.Errorf("intelligent_temp must be in [0, 2], got %g", c.IntelligentTemp)
	}
	if len(c.ProtectedKeywords) > 64 || len(c.SystemWhitelistKeywords) > 64 || len(c.SystemBlacklistKeywords) > 64 {
		return fmt.Errorf("keyword lists capped at 64 entries")
	}
	for _, kw := range c.ProtectedKeywords {
		if len(strings.TrimSpace(kw)) == 0 || len(kw) > 128 {
			return fmt.Errorf("protected keyword %q invalid", kw)
		}
	}
	for _, kw := range c.SystemWhitelistKeywords {
		if len(strings.TrimSpace(kw)) == 0 || len(kw) > 128 {
			return fmt.Errorf("system_whitelist keyword %q invalid", kw)
		}
	}
	for _, kw := range c.SystemBlacklistKeywords {
		if len(strings.TrimSpace(kw)) == 0 || len(kw) > 128 {
			return fmt.Errorf("system_blacklist keyword %q invalid", kw)
		}
	}
	return nil
}
