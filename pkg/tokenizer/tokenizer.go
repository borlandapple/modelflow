// Package tokenizer 提供轻量级 Token 估算能力。
//
// 设计约束（见 docs/08-accounting/01-Token统计规范.md）：
//   - 不引入重依赖（不绑定 tiktoken 等原生库），先估算、调用后由 Provider 返回值校准。
//   - 估算结果必须标记为 ESTIMATED，不能伪装成 Provider 实际值。
//   - 估算只用于调用前的预算预留和上下文窗口检查。
package tokenizer

import (
	"math"
	"unicode"
)

// Precision 表示估算精度等级（与 usage_ledger.token_precision 枚举一致）。
const (
	PrecisionProvider  = "PRECISE_PROVIDER"
	PrecisionTokenizer = "PRECISE_TOKENIZER"
	PrecisionEstimated = "ESTIMATED"
)

// Message 是参与估算的最小消息结构。
type Message struct {
	Role    string
	Content string
}

// perMessageOverhead 覆盖 role、分隔符等协议开销（经验值）。
const perMessageOverhead = 4

// replyPriming 是模型回复引导 Token 的固定开销。
const replyPriming = 3

// EstimateText 估算纯文本的 Token 数。
//
// 规则（经验估算，非精确分词）：
//   - CJK 字符约 1.5 字符 / Token；
//   - 其他字符约 4 字符 / Token；
//   - 代码与 JSON 的符号密度高于自然语言，估算偏低属预期，调用后由 Provider 值校准。
func EstimateText(s string) int {
	if s == "" {
		return 0
	}
	var cjk, other int
	for _, r := range s {
		if isCJK(r) {
			cjk++
		} else {
			other++
		}
	}
	tokens := float64(cjk)/1.5 + float64(other)/4.0
	if tokens < 1 {
		return 1
	}
	return int(math.Ceil(tokens))
}

// EstimateMessages 估算一组消息的输入 Token（含协议开销）。
func EstimateMessages(msgs []Message) int {
	if len(msgs) == 0 {
		return 0
	}
	total := replyPriming
	for _, m := range msgs {
		total += perMessageOverhead
		total += EstimateText(m.Role)
		total += EstimateText(m.Content)
	}
	return total
}

// EstimateChat 估算完整请求的输入 Token：消息 + 额外文本（Tool 定义、JSON Schema 等）。
func EstimateChat(msgs []Message, extraText string) int {
	return EstimateMessages(msgs) + EstimateText(extraText)
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}
