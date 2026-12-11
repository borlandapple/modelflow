package optimizer

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

var exampleMarkerRe = regexp.MustCompile(`(?i)(示例|例如|比如|举例|example|e\.g\.)`)

// TrimSystem 精简 System Prompt。
//
// 默认行为只做「安全删除」：黑名单行（不含保护片段）与重复空白。
// 仅当显式开启 RemoveSystemExamples 时，才会删除紧跟在「示例/例如/example」行之后的
// 代码块占位符，并把对应片段标记为 AllowedRemoval（有意删除），其余保护片段零丢失。
func TrimSystem(text string, cfg types.RuleConfig, frags []types.ProtectedFragment) (string, int, []string) {
	if text == "" {
		return text, 0, nil
	}

	byPlaceholder := make(map[string]*types.ProtectedFragment, len(frags))
	for i := range frags {
		if frags[i].Placeholder != "" {
			byPlaceholder[frags[i].Placeholder] = &frags[i]
		}
	}

	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	var warnings []string
	removed := 0
	prevMeaningful := ""

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			kept = append(kept, line)
			continue
		}
		if matchesAnyKeyword(trimmed, cfg.SystemWhitelistKeywords) {
			kept = append(kept, line)
			prevMeaningful = trimmed
			continue
		}

		hasProtected := containsPlaceholder(trimmed, byPlaceholder)
		if matchesAnyKeyword(trimmed, cfg.SystemBlacklistKeywords) && !hasProtected {
			removed++
			continue
		}

		if cfg.RemoveSystemExamples && exampleMarkerRe.MatchString(prevMeaningful) {
			if frag := placeholderOnly(trimmed, byPlaceholder); frag != nil && frag.Type == types.FragmentCodeBlock {
				frag.AllowedRemoval = true
				removed++
				warnings = append(warnings, fmt.Sprintf("删除 System 示例代码块（%s）", frag.Type))
				continue
			}
		}

		kept = append(kept, line)
		prevMeaningful = trimmed
	}

	result := strings.Join(kept, "\n")
	return result, removed, warnings
}

func matchesAnyKeyword(text string, keywords []string) bool {
	if text == "" || len(keywords) == 0 {
		return false
	}
	lower := strings.ToLower(text)
	for _, kw := range keywords {
		if kw = strings.ToLower(strings.TrimSpace(kw)); kw != "" && strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func containsPlaceholder(text string, byPlaceholder map[string]*types.ProtectedFragment) bool {
	for ph := range byPlaceholder {
		if strings.Contains(text, ph) {
			return true
		}
	}
	return false
}

func placeholderOnly(text string, byPlaceholder map[string]*types.ProtectedFragment) *types.ProtectedFragment {
	if frag, ok := byPlaceholder[text]; ok {
		return frag
	}
	return nil
}
