package optimizer

import (
	"strings"
	"unicode/utf8"

	"github.com/modelflow/modelflow/internal/prompt/analyzer"
	"github.com/modelflow/modelflow/internal/prompt/types"
)

// WorkingMessage 是优化过程中的中间消息（Content 中保护片段已替换为占位符）。
type WorkingMessage struct {
	Index            int
	Role             string
	Category         string
	Original         string
	Content          string
	Fragments        []types.ProtectedFragment
	MessageProtected bool
	// Recent 表示该历史消息位于「最近 N 条」保护窗口内。
	Recent bool
}

// Flags 是单次优化的规则开关。
type Flags struct {
	Whitespace      bool
	Deduplicate     bool
	SystemTrim      bool
	HistoryCompress bool
}

// Result 是规则压缩结果。
type Result struct {
	Messages           []WorkingMessage
	Changes            []types.Change
	AppliedRules       []string
	Warnings           []string
	CompressedMessages int
}

// Compressor 是规则压缩主流程。
type Compressor struct {
	cfg types.RuleConfig
}

// NewCompressor 创建规则压缩器。
func NewCompressor(cfg types.RuleConfig) *Compressor {
	return &Compressor{cfg: cfg.WithDefaults()}
}

// Run 依次执行空白压缩、重复合并、System 精简与历史压缩。
func (c *Compressor) Run(messages []WorkingMessage, flags Flags) Result {
	res := Result{Messages: make([]WorkingMessage, 0, len(messages))}
	applied := map[string]bool{}

	for _, m := range messages {
		if !c.eligible(m) {
			res.Messages = append(res.Messages, m)
			continue
		}

		text := m.Content
		before := utf8.RuneCountInString(text)
		changed := false

		if flags.Whitespace && c.cfg.RuleEnabled(types.RuleWhitespace) {
			if next, ok := CompressWhitespace(text); ok {
				text = next
				changed = true
				applied[types.RuleWhitespace] = true
				res.addChange(types.RuleWhitespace, m.Index, "压缩空白与空行", before, text)
			}
		}

		if flags.Deduplicate && c.cfg.RuleEnabled(types.RuleDeduplicate) {
			if next, removed := analyzer.DedupeAdjacent(text, protectedChecker(m.Fragments)); removed > 0 {
				text = next
				changed = true
				applied[types.RuleDeduplicate] = true
				res.addChange(types.RuleDeduplicate, m.Index, "合并相邻重复语句", before, text)
			}
		}

		if flags.SystemTrim && (m.Category == types.CategorySystem || m.Category == types.CategoryDeveloper) {
			if next, removed, warnings := TrimSystem(text, c.cfg, m.Fragments); removed > 0 && next != text {
				text = next
				changed = true
				applied[types.RuleSystemTrim] = true
				res.addChange(types.RuleSystemTrim, m.Index, "精简 System Prompt 冗余内容", before, text)
				res.Warnings = append(res.Warnings, warnings...)
			}
		}

		if flags.HistoryCompress && m.Category == types.CategoryHistory {
			if next, ok := CompressHistoryMessage(text, m.Fragments, c.cfg.HistoryMaxRunes); ok {
				text = next
				changed = true
				applied[types.RuleHistoryCompress] = true
				res.addChange(types.RuleHistoryCompress, m.Index, "按近因策略压缩历史消息", before, text)
			}
		}

		if changed {
			res.CompressedMessages++
		}

		m.Content = text
		res.Messages = append(res.Messages, m)
	}

	for _, rule := range []string{types.RuleWhitespace, types.RuleDeduplicate, types.RuleSystemTrim, types.RuleHistoryCompress} {
		if applied[rule] {
			res.AppliedRules = append(res.AppliedRules, rule)
		}
	}
	return res
}

func (c *Compressor) eligible(m WorkingMessage) bool {
	if m.MessageProtected {
		return false
	}
	switch m.Category {
	case types.CategoryCurrentUser:
		return true
	case types.CategoryHistory:
		return c.cfg.CompressHistory && !m.Recent
	case types.CategorySystem, types.CategoryDeveloper:
		return c.cfg.OptimizeSystem && c.cfg.RuleEnabled(types.RuleSystemTrim)
	default:
		return false
	}
}

func (r *Result) addChange(ruleID string, index int, desc string, before int, after string) {
	r.Changes = append(r.Changes, types.Change{
		RuleID:       ruleID,
		MessageIndex: index,
		Description:  desc,
		BeforeChars:  before,
		AfterChars:   utf8.RuneCountInString(after),
	})
}

// protectedChecker 构造「文本是否包含保护占位符」的判断函数。
func protectedChecker(frags []types.ProtectedFragment) func(string) bool {
	return func(s string) bool {
		for _, f := range frags {
			if f.Placeholder != "" && strings.Contains(s, f.Placeholder) {
				return true
			}
		}
		return false
	}
}
