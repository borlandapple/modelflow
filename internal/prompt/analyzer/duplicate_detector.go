package analyzer

import (
	"sort"
	"strings"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

// DuplicateDetector 检测重复内容（只做标记与报告，不直接删除）。
type DuplicateDetector struct{}

// NewDuplicateDetector 创建重复内容检测器。
func NewDuplicateDetector() *DuplicateDetector {
	return &DuplicateDetector{}
}

// Detect 检测消息级重复与 System/User 指令重复。
func (d *DuplicateDetector) Detect(messages []types.Message) []types.DuplicateGroup {
	var groups []types.DuplicateGroup

	// 1. 完全相同的 user / assistant 消息。
	byText := map[string][]int{}
	var order []string
	for i, m := range messages {
		role := types.NormalizeRole(m.Role)
		if role != types.RoleUser && role != types.RoleAssistant {
			continue
		}
		norm := normalizeText(m.Content)
		if norm == "" {
			continue
		}
		if _, ok := byText[norm]; !ok {
			order = append(order, norm)
		}
		byText[norm] = append(byText[norm], i)
	}
	for _, norm := range order {
		idx := byText[norm]
		if len(idx) < 2 {
			continue
		}
		groups = append(groups, types.DuplicateGroup{
			Kind:           "message",
			NormalizedText: truncate(norm, 120),
			Occurrences:    len(idx),
			MessageIndexes: idx,
			Suggestion:     "可保留最早一条，其余作为重复上下文压缩",
		})
	}

	// 2. System Prompt 与 User 消息中重复的指令：System 优先。
	systemSentences := map[string]bool{}
	for _, m := range messages {
		if types.NormalizeRole(m.Role) != types.RoleSystem {
			continue
		}
		for _, s := range SplitSentences(m.Content) {
			if norm := normalizeText(s); len([]rune(norm)) >= 8 {
				systemSentences[norm] = true
			}
		}
	}
	if len(systemSentences) > 0 {
		seen := map[string][]int{}
		var sentenceOrder []string
		for i, m := range messages {
			if types.NormalizeRole(m.Role) != types.RoleUser {
				continue
			}
			for _, s := range SplitSentences(m.Content) {
				norm := normalizeText(s)
				if !systemSentences[norm] {
					continue
				}
				if _, ok := seen[norm]; !ok {
					sentenceOrder = append(sentenceOrder, norm)
				}
				seen[norm] = appendUnique(seen[norm], i)
			}
		}
		for _, norm := range sentenceOrder {
			groups = append(groups, types.DuplicateGroup{
				Kind:           "system_priority",
				NormalizedText: truncate(norm, 120),
				Occurrences:    len(seen[norm]) + 1,
				MessageIndexes: seen[norm],
				Suggestion:     "与 System 指令重复，保留 System 版本",
			})
		}
	}

	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].Kind != groups[j].Kind {
			return groups[i].Kind < groups[j].Kind
		}
		return groups[i].NormalizedText < groups[j].NormalizedText
	})
	return groups
}

// DedupeAdjacent 合并相邻的重复语句/行（不含保护占位符的单元）。
// 返回合并后的文本与被删除的重复单元数。
func DedupeAdjacent(text string, hasProtected func(string) bool) (string, int) {
	if text == "" {
		return text, 0
	}

	units := SplitSentences(text)
	if len(units) < 2 {
		return text, 0
	}

	var b strings.Builder
	removed := 0
	prevNorm := ""
	prevKept := false
	for _, unit := range units {
		norm := normalizeText(unit)
		if norm == "" {
			b.WriteString(unit)
			continue
		}
		if prevKept && norm == prevNorm && !hasProtected(unit) {
			removed++
			continue
		}
		b.WriteString(unit)
		prevNorm = norm
		prevKept = true
	}
	if removed == 0 {
		return text, 0
	}
	return b.String(), removed
}

// SplitSentences 按中英文句末标点与换行切分文本，保留分隔符。
func SplitSentences(text string) []string {
	var units []string
	var b strings.Builder
	for _, r := range text {
		b.WriteRune(r)
		switch r {
		case '。', '！', '？', '；', '\n', '!', '?', ';':
			units = append(units, b.String())
			b.Reset()
		case '.':
			// 英文句号：仅在小数点、版本号以外才视为句末。
			units = append(units, b.String())
			b.Reset()
		}
	}
	if b.Len() > 0 {
		units = append(units, b.String())
	}
	return units
}

func normalizeText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func appendUnique(list []int, v int) []int {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
