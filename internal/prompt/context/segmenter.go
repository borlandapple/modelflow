// Package context 上下文压缩引擎。
//
// segmenter.go 将历史消息划分成可以独立压缩的区间（turn pair + recent window + tool pair）。
package context

import (
	"fmt"
	"strings"
)

// SegmentKind 是分段类型。
type SegmentKind string

const (
	// SegmentRecent 是最近保留窗口（不压缩，完整保留）。
	SegmentRecent SegmentKind = "recent"
	// SegmentTask 是早期完整轮次（可以规则压缩或摘要）。
	SegmentTask SegmentKind = "task"
	// SegmentSystem 是 system/developer（始终完整保留）。
	SegmentSystem SegmentKind = "system"
	// SegmentToolPair 是 Tool Call + Tool Result 成对（必须一起处理）。
	SegmentToolPair SegmentKind = "tool_pair"
	// SegmentSingle 是没有明确轮次归属的零散消息。
	SegmentSingle SegmentKind = "single"
)

// Segment 是一个可独立处理的历史区间。
type Segment struct {
	Kind     SegmentKind `json:"kind"`
	Start    int         `json:"start"`
	End      int         `json:"end"` // 闭区间
	Tokens   int64       `json:"tokens"`
	Preserve bool        `json:"preserve"` // 是否强制保留（不允许裁剪）
}

// DefaultSegmenter 默认分段器（Phase 1 规则实现）。
type DefaultSegmenter struct {
	MinRecentTurns int
	MaxRecentTurns int
}

// NewDefaultSegmenter 创建默认分段器，参数来自 TriggerPolicy。
func NewDefaultSegmenter(minRecent, maxRecent int) *DefaultSegmenter {
	if minRecent <= 0 {
		minRecent = 2
	}
	if maxRecent < minRecent {
		maxRecent = minRecent
	}
	return &DefaultSegmenter{MinRecentTurns: minRecent, MaxRecentTurns: maxRecent}
}

// Segment 把 history 切成若干 Segment。
//
// 算法：
//  1. 先识别头部 system/developer（保留为 SegmentSystem）。
//  2. 从尾部回扫，按 user→(assistant→tool_call→tool_result)* 轮次聚合，
//     取 MinRecentTurns~MaxRecentTurns 轮次标记为 SegmentRecent。
//  3. 尾部没被 recent 覆盖的轮次：标记为 SegmentTask（可压缩）。
//  4. 零散 tool_result 紧跟 tool_call：打包成 SegmentToolPair。
//
// 输出段的 Start/End 都是 history slice 的 0-based 下标。
func (s *DefaultSegmenter) Segment(history []MessageEntry) []Segment {
	var out []Segment
	if len(history) == 0 {
		return out
	}

	// 1. 头部 system/developer
	headEnd := 0
	for headEnd < len(history) {
		r := history[headEnd].Role
		if r == "system" || r == "developer" {
			headEnd++
			continue
		}
		break
	}
	if headEnd > 0 {
		out = append(out, Segment{
			Kind:     SegmentSystem,
			Start:    0,
			End:      headEnd - 1,
			Tokens:   sumTokens(history[0:headEnd]),
			Preserve: true,
		})
	}

	body := history[headEnd:]
	if len(body) == 0 {
		return out
	}

	// 2. 回扫轮次，建立 turn 边界
	// 一轮 = 从 user 开始，到下一个 user 之前的 assistant/tool_call/tool_result。
	type turn struct {
		start, end int // body 下标
		tokens     int64
	}
	var turns []turn
	currentStart := -1
	for i, m := range body {
		if m.Role == "user" {
			if currentStart >= 0 {
				turns = append(turns, turn{currentStart, i - 1, sumTokens(body[currentStart:i])})
			}
			currentStart = i
		}
	}
	if currentStart >= 0 {
		turns = append(turns, turn{currentStart, len(body) - 1, sumTokens(body[currentStart:])})
	}

	// 3. 分配 recent / task
	var recentCount, taskCount int
	if len(turns) >= s.MinRecentTurns {
		recentCount = s.MaxRecentTurns
		if recentCount > len(turns) {
			recentCount = len(turns)
		}
		if recentCount < s.MinRecentTurns {
			recentCount = s.MinRecentTurns
		}
	} else {
		// 轮次太少，全部 recent
		recentCount = len(turns)
	}
	taskCount = len(turns) - recentCount

	bodyOffset := headEnd

	for i := 0; i < taskCount; i++ {
		t := turns[i]
		out = append(out, Segment{
			Kind:   SegmentTask,
			Start:  bodyOffset + t.start,
			End:    bodyOffset + t.end,
			Tokens: t.tokens,
		})
	}
	for i := taskCount; i < len(turns); i++ {
		t := turns[i]
		out = append(out, Segment{
			Kind:     SegmentRecent,
			Start:    bodyOffset + t.start,
			End:      bodyOffset + t.end,
			Tokens:   t.tokens,
			Preserve: true,
		})
	}

	return out
}

// String 用于日志。
func (k SegmentKind) String() string { return string(k) }

func sumTokens(msgs []MessageEntry) int64 {
	var total int64
	for _, m := range msgs {
		total += m.Tokens
	}
	return total
}

// summarize 输出便于日志的分段字符串（单测可用）。
func SummarizeSegments(segs []Segment) string {
	if len(segs) == 0 {
		return "(empty)"
	}
	var parts []string
	for _, s := range segs {
		preserve := ""
		if s.Preserve {
			preserve = "*"
		}
		parts = append(parts, fmt.Sprintf("%s%s[%d..%d,t=%d]", s.Kind, preserve, s.Start, s.End, s.Tokens))
	}
	return strings.Join(parts, " ")
}
