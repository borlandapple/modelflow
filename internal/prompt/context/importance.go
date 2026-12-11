// Package context 上下文压缩引擎。
//
// importance.go 实现确定性规则的重要性评分。
// Phase 1 只用规则打分；LLM 打分留待后续。
//
// 设计参考 docs/05-prompt/05-上下文压缩引擎设计.md 第 6 节。
package context

import (
	"regexp"
	"strings"
)

// ImportanceScorer 是消息重要性评分器（Phase 1 规则实现）。
type ImportanceScorer struct {
	// 当前请求关键词（来自最后一条 user 消息，用于任务相关性打分）。
	currentKeywords map[string]struct{}
}

// NewImportanceScorer 创建评分器；currentUser 是当前 user 请求的文本，用于抽取关键词。
func NewImportanceScorer(currentUser string) *ImportanceScorer {
	return &ImportanceScorer{currentKeywords: extractKeywords(currentUser)}
}

// Score 给历史消息打分并赋保留等级。
//
// 打分维度（归一化到 0~1）：
//   - 角色权重：system/developer → P0；tool 有 ToolCall → P0；tool 无 ToolCall → 按内容；user/assistant 参与任务维度
//   - 最近性：越新分越高（0.30）
//   - 长度：较长消息分更高（0.20）
//   - 约束词命中：含禁止/必须/不得/不能 等 → 加约束分（0.25）
//   - 关键词命中：含 currentUser 的关键词 → 加相关性分（0.20）
//   - 代码/文件命中：含反引号/路径/版本号 → 加独特性分（0.05）
//
// 硬性保留规则（不可被评分覆盖）：见 isHardProtected。
func (s *ImportanceScorer) Score(history []MessageEntry) []MessageEntry {
	out := make([]MessageEntry, len(history))
	copy(out, history)

	if len(out) == 0 {
		return out
	}

	total := len(out)
	for i, m := range out {
		// 硬性保留优先
		if isHardProtected(m) {
			out[i].Level = LevelP0
			out[i].Importance = 1.0
			out[i].Recent = i >= total-2 // 最后两轮标为 Recent
			continue
		}

		// 最近性：0→1，total-1→0.30（线性从 1 滑到 0.30）
		recency := 0.30
		if total > 1 {
			recency = 0.30 + (1.0-0.30)*float64(i)/float64(total-1)
		}

		// 长度分：归一化到 0~1
		lenScore := normalizeLengthScore(m.Content, history)

		// 约束词分
		constraintScore := constraintScore(m.Content)

		// 关键词相关分
		relevanceScore := keywordOverlap(m.Content, s.currentKeywords)

		// 独特性（代码/文件/版本）
		uniqueScore := uniqueScore(m.Content)

		mixed := roleBias(m.Role) +
			0.30*recency +
			0.20*lenScore +
			0.25*constraintScore +
			0.20*relevanceScore +
			0.05*uniqueScore

		if mixed > 1 {
			mixed = 1
		}
		out[i].Importance = mixed
		out[i].Level = classifyLevel(mixed, m.Role)
		out[i].Recent = i >= total-2
	}
	return out
}

// isHardProtected 是硬性保留规则。
//
// 来自设计文档 6.3 节 + P04/P05 已有保护逻辑。
func isHardProtected(m MessageEntry) bool {
	switch m.Role {
	case "system", "developer":
		return true
	case "tool":
		// Tool Result 必须和 Tool Call 成对保留（Segment 阶段保证），
		// 单条 tool 消息在评分阶段先按 P1 处理，分段再做 pair。
		return false
	}
	return false
}

// classifyLevel 根据分数和角色打保留等级。
func classifyLevel(score float64, role string) RetentionLevel {
	if role == "system" || role == "developer" {
		return LevelP0
	}
	switch {
	case score >= 0.80:
		return LevelP1
	case score >= 0.55:
		return LevelP2
	default:
		return LevelP3
	}
}

func roleBias(role string) float64 {
	switch role {
	case "tool":
		return 0.60 // 工具结果默认重要，具体再看内容
	case "assistant":
		return 0.40
	case "user":
		return 0.50
	default:
		return 0.20
	}
}

var constraintRe = regexp.MustCompile(`(?i)(禁止|不得|不能|不允许|必须|务必|请严格|严禁|不能做|绝对|禁止出现|不得出现)`)

func constraintScore(content string) float64 {
	if constraintRe.MatchString(content) {
		return 1
	}
	return 0
}

var codeRe = regexp.MustCompile("`[^`]+`|```|(?:^|\\s)(?:/|\\.\\./)[A-Za-z0-9_.\\-/]+\\.(?:go|ts|js|py|md|json|yaml|yml|sql)")
var versionRe = regexp.MustCompile(`\bv?\d+\.\d+(?:\.\d+)?\b`)

func uniqueScore(content string) float64 {
	if codeRe.MatchString(content) || versionRe.MatchString(content) {
		return 1
	}
	return 0
}

func normalizeLengthScore(content string, all []MessageEntry) float64 {
	if len(all) == 0 {
		return 0
	}
	maxLen := 0
	for _, m := range all {
		if len(m.Content) > maxLen {
			maxLen = len(m.Content)
		}
	}
	if maxLen == 0 {
		return 0
	}
	score := float64(len(content)) / float64(maxLen)
	if score > 1 {
		score = 1
	}
	return score
}

func keywordOverlap(content string, keywords map[string]struct{}) float64 {
	if len(keywords) == 0 {
		return 0
	}
	matched := 0
	lower := strings.ToLower(content)
	for kw := range keywords {
		if strings.Contains(lower, kw) {
			matched++
		}
	}
	return float64(matched) / float64(len(keywords))
}

// extractKeywords 从文本里抽取小写关键词（停用词过滤 + 长度 >= 3）。
func extractKeywords(text string) map[string]struct{} {
	stop := map[string]struct{}{
		"请": {}, "请帮": {}, "请问": {}, "你好": {}, "的": {}, "和": {}, "与": {},
		"以及": {}, "或": {}, "在": {}, "是": {}, "了": {}, "我": {}, "你": {},
	}
	tokens := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r >= 0x4e00)
	})
	out := map[string]struct{}{}
	for _, t := range tokens {
		t = strings.TrimSpace(t)
		if len(t) < 3 {
			continue
		}
		if _, ok := stop[t]; ok {
			continue
		}
		out[t] = struct{}{}
	}
	// 至少返回一个关键词（避免空集合）。
	if len(out) == 0 && strings.TrimSpace(text) != "" {
		out[strings.ToLower(strings.TrimSpace(text))] = struct{}{}
	}
	return out
}
