// Package algorithm 实现 Phase 07 AUTO 路由的纯决策算法（无 DB、无网络依赖）。
package algorithm

import (
	"regexp"
	"strings"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// Message 是复杂度分析所需的最小消息镜像。
type Message struct {
	Role    string
	Content string
}

var (
	// 枚举行：1. / 1、 / 1) / - / * / • 开头
	enumLineRe = regexp.MustCompile(`(?m)^\s*(?:\d+[.、)]|[-*•]\s)`)
)

var (
	codeSignals = []string{"```", "func ", "function", "def ", "class ", "import ", "package ", "<code", "代码", "编程"}
	stepSignals = []string{"step 1", "steps", "步骤", "一步步", "chain of thought", "思维链"}
	jsonSignals = []string{"json", "schema"}
)

// AnalyzeComplexity 按 TASK-P07-002 的 5 信号计数法识别任务复杂度（P1-6 四级制）：
// 长 Prompt(>=1000 token)、代码请求、多步骤、JSON 输出、工具调用各 +1；
// 0 → trivial，1 → simple，2 → medium，3+ → complex。
func AnalyzeComplexity(inputTokens int, msgs []Message, tools int) rtypes.TaskProfile {
	p := rtypes.TaskProfile{
		InputTokens: inputTokens,
		LongPrompt:  inputTokens >= rtypes.LongPromptTokenThreshold,
		NeedsTools:  tools > 0,
	}

	var sb strings.Builder
	for _, m := range msgs {
		sb.WriteString(m.Content)
		sb.WriteByte('\n')
	}
	text := sb.String()
	lower := strings.ToLower(text)

	p.NeedsCode = containsAny(lower, codeSignals)
	p.NeedsJSON = containsAny(lower, jsonSignals)
	p.NeedsVision = strings.Contains(lower, "image_url")
	p.MultiStep = len(enumLineRe.FindAllString(text, -1)) >= 2 || containsAny(lower, stepSignals)

	for _, sig := range []bool{p.LongPrompt, p.NeedsCode, p.MultiStep, p.NeedsJSON, p.NeedsTools} {
		if sig {
			p.SignalCount++
		}
	}
	p.Complexity = rtypes.ComplexityFromSignals(p.SignalCount)
	// 8 维评分与置信度（§7.2/§11/§12）。Level 与五信号等级保持一致，
	// Score 是独立参考分，本期只用于调整路由评分权重。
	p.Result = scorePtr(ScoreComplexity(p.Complexity, inputTokens, msgs, tools))
	return p
}

func scorePtr(r rtypes.ComplexityResult) *rtypes.ComplexityResult {
	return &r
}

func containsAny(text string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(text, n) {
			return true
		}
	}
	return false
}
