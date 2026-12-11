package analyzer

import (
	"encoding/json"
	"testing"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

func TestStructureAnalyzer_RolesAndHistory(t *testing.T) {
	req := &types.PromptRequest{
		RequestID: "req-1",
		Messages: []types.Message{
			{Role: "system", Content: "你是助手。"},
			{Role: "developer", Content: "遵循开发者规则。"},
			{Role: "user", Content: "第一轮问题 123"},
			{Role: "assistant", Content: "第一轮回答"},
			{Role: "tool", Content: `{"result":"ok"}`},
			{Role: "user", Content: "当前问题"},
		},
		Tools: []json.RawMessage{json.RawMessage(`{"type":"function","function":{"name":"search"}}`)},
	}

	analyzed := NewStructureAnalyzer(NewDetector(nil)).Analyze(req, types.DefaultRuleConfig())
	if !analyzed.HasSystem || !analyzed.HasTools {
		t.Fatalf("应识别 System 与 Tool：%+v", analyzed)
	}
	if analyzed.UserTurns != 2 {
		t.Fatalf("用户轮次应为 2，实际 %d", analyzed.UserTurns)
	}

	wantCategories := []string{
		types.CategorySystem,
		types.CategoryDeveloper,
		types.CategoryHistory,
		types.CategoryHistory,
		types.CategoryTool,
		types.CategoryCurrentUser,
	}
	for i, want := range wantCategories {
		if analyzed.Messages[i].Category != want {
			t.Fatalf("消息 %d 类别应为 %s，实际 %s", i, want, analyzed.Messages[i].Category)
		}
	}
	if !analyzed.Messages[0].Protected {
		t.Fatal("默认配置下 System 应受保护")
	}
	if analyzed.Messages[5].Protected {
		t.Fatal("当前用户消息不应整体受保护")
	}
	if len(analyzed.Messages[2].Fragments) == 0 {
		t.Fatal("历史用户消息中的数字应被识别为保护片段")
	}
	if analyzed.Stats.HistoryMessages != 2 {
		t.Fatalf("历史消息数应为 2，实际 %d", analyzed.Stats.HistoryMessages)
	}
}

func TestStructureAnalyzer_OptionsRelaxProtection(t *testing.T) {
	req := &types.PromptRequest{
		Messages: []types.Message{
			{Role: "system", Content: "你是助手。"},
			{Role: "user", Content: "历史问题"},
			{Role: "assistant", Content: "历史回答"},
			{Role: "user", Content: "当前问题"},
		},
	}
	cfg := types.DefaultRuleConfig()
	cfg.OptimizeSystem = true
	cfg.CompressHistory = true

	analyzed := NewStructureAnalyzer(NewDetector(nil)).Analyze(req, cfg)
	if analyzed.Messages[0].Protected {
		t.Fatal("OptimizeSystem=true 时 System 应允许精简")
	}
	if analyzed.Messages[1].Protected || analyzed.Messages[2].Protected {
		t.Fatal("CompressHistory=true 时历史消息应允许压缩")
	}
}

func TestStructureAnalyzer_JSONSchemaForcesProtection(t *testing.T) {
	req := &types.PromptRequest{
		Messages: []types.Message{
			{Role: "user", Content: `{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`},
		},
	}
	analyzed := NewStructureAnalyzer(NewDetector(nil)).Analyze(req, types.DefaultRuleConfig())
	if !analyzed.Messages[0].Protected {
		t.Fatal("JSON Schema 消息应整体受保护")
	}
}
