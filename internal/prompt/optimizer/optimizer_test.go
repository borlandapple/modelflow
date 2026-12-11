package optimizer

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

func TestCompressWhitespace(t *testing.T) {
	got, changed := CompressWhitespace("  你好   世界  \n\n\n\n下一行")
	if !changed {
		t.Fatal("应检测到空白变化")
	}
	if got != "你好 世界\n\n下一行" {
		t.Fatalf("空白压缩结果异常：%q", got)
	}
}

func TestCompressWhitespace_MarkdownIndentPreserved(t *testing.T) {
	text := "- 第一项\n  - 子项"
	got, changed := CompressWhitespace(text)
	if changed || got != text {
		t.Fatalf("Markdown 缩进不应被破坏：changed=%v got=%q", changed, got)
	}
}

func TestCompressHistoryMessage_KeepsProtected(t *testing.T) {
	prefix := strings.Repeat("旧日志内容", 30)
	const number = "123456789"
	suffix := strings.Repeat("尾部日志", 30)
	text := prefix + " " + number + " " + suffix

	start := strings.Index(text, number)
	frags := []types.ProtectedFragment{{
		Type:        types.FragmentNumber,
		Start:       start,
		End:         start + len(number),
		Original:    number,
		Placeholder: "⟦PH⟧",
	}}

	got, changed := CompressHistoryMessage(text, frags, 40)
	if !changed {
		t.Fatal("长历史消息应被压缩")
	}
	if !strings.Contains(got, number) {
		t.Fatalf("保护数字丢失：%q", got)
	}
	if utf8.RuneCountInString(got) >= utf8.RuneCountInString(text) {
		t.Fatalf("压缩后长度未减少：%d -> %d", utf8.RuneCountInString(text), utf8.RuneCountInString(got))
	}
}

func TestCompressHistoryMessage_ShortTextUnchanged(t *testing.T) {
	text := "短消息 123"
	got, changed := CompressHistoryMessage(text, nil, 400)
	if changed || got != text {
		t.Fatalf("短消息不应被压缩：%q", got)
	}
}

func TestTrimSystem_WhitelistBlacklist(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.SystemWhitelistKeywords = []string{"核心规则"}
	cfg.SystemBlacklistKeywords = []string{"无关"}

	text := "核心规则 无关内容\n无关的说明\n保留这一行"
	got, removed, _ := TrimSystem(text, cfg, nil)
	if removed != 1 {
		t.Fatalf("应删除 1 行，实际 %d", removed)
	}
	if strings.Contains(got, "无关的说明") {
		t.Fatalf("黑名单行未删除：%q", got)
	}
	if !strings.Contains(got, "核心规则 无关内容") || !strings.Contains(got, "保留这一行") {
		t.Fatalf("白名单行被误删：%q", got)
	}
}

func TestTrimSystem_RemoveExamples(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.RemoveSystemExamples = true

	frags := []types.ProtectedFragment{{
		Type:        types.FragmentCodeBlock,
		Original:    "fmt.Println(1)",
		Placeholder: "⟦PH⟧",
	}}
	text := "示例：\n⟦PH⟧\n其他内容"

	got, removed, warnings := TrimSystem(text, cfg, frags)
	if removed != 1 {
		t.Fatalf("应删除 1 个示例代码块，实际 %d", removed)
	}
	if strings.Contains(got, "⟦PH⟧") {
		t.Fatalf("示例占位符未删除：%q", got)
	}
	if !frags[0].AllowedRemoval {
		t.Fatal("被删除的示例片段应标记 AllowedRemoval")
	}
	if len(warnings) == 0 {
		t.Fatal("删除示例代码块应产生告警说明")
	}
}

func TestTrimSystem_ExamplesDisabledByDefault(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	frags := []types.ProtectedFragment{{Type: types.FragmentCodeBlock, Original: "x", Placeholder: "⟦PH⟧"}}
	text := "示例：\n⟦PH⟧"

	got, removed, _ := TrimSystem(text, cfg, frags)
	if removed != 0 || got != text || frags[0].AllowedRemoval {
		t.Fatalf("默认不应删除示例代码块：removed=%d got=%q", removed, got)
	}
}

func TestCompressor_Run(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	comp := NewCompressor(cfg)

	messages := []WorkingMessage{
		{
			Index:    0,
			Role:     "user",
			Category: types.CategoryCurrentUser,
			Original: "请帮我分析。请帮我分析。",
			Content:  "请帮我分析。请帮我分析。",
		},
		{
			Index:            1,
			Role:             "assistant",
			Category:         types.CategoryHistory,
			Original:         "历史回答。历史回答。",
			Content:          "历史回答。历史回答。",
			MessageProtected: true,
		},
		{
			Index:    2,
			Role:     "user",
			Category: types.CategoryHistory,
			Original: "旧问题。旧问题。",
			Content:  "旧问题。旧问题。",
			Recent:   true,
		},
	}

	res := comp.Run(messages, Flags{Whitespace: true, Deduplicate: true, HistoryCompress: true})
	if len(res.Messages) != 3 {
		t.Fatalf("消息数量不应变化：%d", len(res.Messages))
	}
	if strings.Contains(res.Messages[0].Content, "请帮我分析。请帮我分析。") {
		t.Fatalf("当前用户消息重复语句未合并：%q", res.Messages[0].Content)
	}
	if res.Messages[1].Content != messages[1].Content {
		t.Fatal("受保护消息不应被改写")
	}
	if res.Messages[2].Content != messages[2].Content {
		t.Fatal("最近历史消息不应被压缩")
	}
	if res.CompressedMessages != 1 {
		t.Fatalf("应只有 1 条消息被改写，实际 %d", res.CompressedMessages)
	}
	found := false
	for _, r := range res.AppliedRules {
		if r == types.RuleDeduplicate {
			found = true
		}
	}
	if !found {
		t.Fatalf("applied_rules 应包含 %s：%v", types.RuleDeduplicate, res.AppliedRules)
	}
}
