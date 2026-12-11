package optimizer

import (
	"strings"
	"unicode/utf8"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

const (
	// minHistoryGapRunes 低于该长度的普通文本段不做截断（避免噪声改动）。
	minHistoryGapRunes = 24
	// historyRetentionRatio 历史压缩的保留比例。
	// 验证器要求整体长度不低于 60%，这里统一保留 70%，既能节省 Token 又不会被自动回滚。
	historyRetentionRatio = 0.7
)

// CompressHistoryMessage 压缩一条较早的历史消息。
//
// 策略：只在消息长度超过 maxRunes 时触发；保护片段之间的普通文本保留前 70%，
// 保护片段本身原样保留（因此代码块、数字、URL 等关键值不会丢失）。
func CompressHistoryMessage(text string, frags []types.ProtectedFragment, maxRunes int) (string, bool) {
	if text == "" {
		return text, false
	}
	if maxRunes <= 0 {
		maxRunes = types.DefaultHistoryMaxRunes
	}
	if utf8.RuneCountInString(text) <= maxRunes {
		return text, false
	}

	sorted := make([]types.ProtectedFragment, 0, len(frags))
	for _, f := range frags {
		if f.Start >= 0 && f.End <= len(text) && f.End > f.Start {
			sorted = append(sorted, f)
		}
	}
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Start < sorted[i-1].Start {
			return text, false
		}
	}

	var b strings.Builder
	cursor := 0
	truncated := false
	for _, f := range sorted {
		if f.Start < cursor {
			continue
		}
		if next, cut := shrinkGap(text[cursor:f.Start]); cut {
			truncated = true
			b.WriteString(next)
		} else {
			b.WriteString(text[cursor:f.Start])
		}
		b.WriteString(text[f.Start:f.End])
		cursor = f.End
	}
	if next, cut := shrinkGap(text[cursor:]); cut {
		truncated = true
		b.WriteString(next)
	} else {
		b.WriteString(text[cursor:])
	}

	if !truncated {
		return text, false
	}
	result := b.String()
	if result == text {
		return text, false
	}
	return result, true
}

// shrinkGap 将普通文本段压缩到保留比例的头部。
func shrinkGap(s string) (string, bool) {
	runes := []rune(s)
	if len(runes) <= minHistoryGapRunes {
		return s, false
	}
	keep := int(float64(len(runes)) * historyRetentionRatio)
	if keep < 1 {
		keep = 1
	}
	return string(runes[:keep]) + "…（已压缩）", true
}
