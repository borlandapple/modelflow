package analyzer

import (
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

func TestDuplicateDetector_MessageAndSystemPriority(t *testing.T) {
	messages := []types.Message{
		{Role: "system", Content: "请使用中文回答。"},
		{Role: "user", Content: "请使用中文回答。另外列出结果。"},
		{Role: "assistant", Content: "好的。"},
		{Role: "user", Content: "请使用中文回答。另外列出结果。"},
	}

	groups := NewDuplicateDetector().Detect(messages)
	if len(groups) == 0 {
		t.Fatal("应检测到重复内容")
	}

	var sawMessage, sawSystemPriority bool
	for _, g := range groups {
		switch g.Kind {
		case "message":
			sawMessage = true
			if g.Occurrences < 2 {
				t.Fatalf("消息级重复出现次数异常：%+v", g)
			}
		case "system_priority":
			sawSystemPriority = true
		}
	}
	if !sawMessage {
		t.Fatal("未检测到完全重复的消息")
	}
	if !sawSystemPriority {
		t.Fatal("未检测到 System 与 User 的重复指令")
	}
}

func TestDedupeAdjacent(t *testing.T) {
	text := "请用中文回答。请用中文回答。然后输出结果。"
	got, removed := DedupeAdjacent(text, func(string) bool { return false })
	if removed != 1 {
		t.Fatalf("应删除 1 个重复语句，实际 %d", removed)
	}
	if strings.Count(got, "请用中文回答。") != 1 {
		t.Fatalf("重复语句未合并：%q", got)
	}
	if !strings.Contains(got, "然后输出结果。") {
		t.Fatalf("非重复内容被误删：%q", got)
	}
}

func TestDedupeAdjacent_Protected(t *testing.T) {
	text := "A。A。"
	got, removed := DedupeAdjacent(text, func(s string) bool { return true })
	if removed != 0 || got != text {
		t.Fatalf("含保护内容时不应合并，got=%q removed=%d", got, removed)
	}
}
