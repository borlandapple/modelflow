package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
	"github.com/modelflow/modelflow/internal/prompt/types"
)

func newEngine() *PromptEngine {
	return NewPromptEngine(nil, nil, nil)
}

// lowTriggerRules 把智能优化触发门槛降到最低（100 token），
// 便于单测用较短输入覆盖 executor 调用路径。
type lowTriggerRules struct{}

func (lowTriggerRules) Load(ctx context.Context, tenantID string) (types.RuleConfig, error) {
	cfg := types.DefaultRuleConfig()
	cfg.IntelligentTriggerTokens = 100
	return cfg, nil
}

func (lowTriggerRules) Save(ctx context.Context, tenantID string, cfg types.RuleConfig) (types.RuleConfig, error) {
	return cfg, nil
}

// compressiblePrompt 是足够长且可被规则压缩的输入，用于进入智能优化判定分支。
// 不含代码反引号/URL 等保护片段，避免触发保护片段恢复与回滚。
func compressiblePrompt() string {
	// 每行内容各不相同以避开 deduplicate 规则；仅多余空格被压缩，长度比 >= 0.6。
	parts := []string{"请对以下产品需求做简要总结，保留关键事实与约束条件，不要编造内容。"}
	for i := 0; i < 24; i++ {
		parts = append(parts, fmt.Sprintf("第%d条需求：系统需要支持用户管理、权限分配与审计日志，  并确保操作可追溯。", i+1))
	}
	parts = append(parts, "请直接输出摘要正文。")
	return strings.Join(parts, "\n")
}

func TestSetIntelligentOptimizerEnabled(t *testing.T) {
	e := newEngine()
	if e.intelligentGloballyDisabled {
		t.Fatal("默认构造应保持智能优化开启（兼容既有行为）")
	}
	e.SetIntelligentOptimizerEnabled(false)
	if !e.intelligentGloballyDisabled {
		t.Fatal("SetIntelligentOptimizerEnabled(false) 应设置全局禁用标记")
	}
	e.SetIntelligentOptimizerEnabled(true)
	if e.intelligentGloballyDisabled {
		t.Fatal("SetIntelligentOptimizerEnabled(true) 应恢复智能优化")
	}
}

func TestOptimize_GlobalDisableForcesIntelligentOff(t *testing.T) {
	// 注入 executor 并计数：若全局开关接线断开，executor 必然被调用，
	// 仅断言 Skipped 会在 nil executor 场景下产生假阳性。
	called := 0
	executor := promptiface.OptimizationModelExecutorFunc(
		func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
			called++
			return &promptiface.OptimizationResult{}, nil
		})
	e := NewPromptEngine(nil, lowTriggerRules{}, executor)
	e.SetIntelligentOptimizerEnabled(false)
	// 使用可被规则压缩的输入，确保流程能进入智能优化判定分支。
	res, err := e.Optimize(context.Background(), &types.PromptRequest{
		RequestID: "req-global-disable",
		Messages:  []types.Message{{Role: "user", Content: compressiblePrompt()}},
		Options:   types.Options{IntelligentOptimize: true},
	})
	if err != nil {
		t.Fatalf("全局关闭智能优化不应阻断规则优化：%v", err)
	}
	if called != 0 {
		t.Fatalf("全局关闭时 executor 不应被调用，实际调用 %d 次", called)
	}
	if res.IntelligentStats.Triggered {
		t.Fatal("全局关闭时不应触发智能优化")
	}
	if !res.IntelligentStats.Skipped {
		t.Fatal("全局关闭时智能优化应标记为 skipped")
	}
	if res.IntelligentStats.SkippedReason != "disabled" {
		t.Fatalf("跳过原因应为 disabled，实际 %q", res.IntelligentStats.SkippedReason)
	}
}

func TestOptimize_GlobalEnableAllowsIntelligent(t *testing.T) {
	called := 0
	executor := promptiface.OptimizationModelExecutorFunc(
		func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
			called++
			return &promptiface.OptimizationResult{}, nil
		})
	e := NewPromptEngine(nil, lowTriggerRules{}, executor)
	e.SetIntelligentOptimizerEnabled(true)
	_, err := e.Optimize(context.Background(), &types.PromptRequest{
		RequestID: "req-global-enable",
		Messages:  []types.Message{{Role: "user", Content: compressiblePrompt()}},
		Options:   types.Options{IntelligentOptimize: true},
	})
	if err != nil {
		t.Fatalf("全局开启智能优化不应报错：%v", err)
	}
	if called == 0 {
		t.Fatal("全局开启且请求要求智能优化时，executor 应被调用")
	}
}

func TestOptimize_PreservesProtectedAndReduces(t *testing.T) {
	content := "请 参考 `chat_service.go` 中的 runAgent 逻辑，   然后回答。\n\n\n\n另外 https://example.com 也要看。"
	res, err := newEngine().Optimize(context.Background(), &types.PromptRequest{
		RequestID: "req-test-1",
		Messages:  []types.Message{{Role: "user", Content: content}},
	})
	if err != nil {
		t.Fatalf("优化失败：%v", err)
	}
	if res.Status != types.StatusSucceeded {
		t.Fatalf("状态应为 %s，实际 %s（warnings=%v）", types.StatusSucceeded, res.Status, res.Warnings)
	}
	optimized := res.OptimizedMessages[0].Content
	for _, want := range []string{"`chat_service.go`", "runAgent", "https://example.com"} {
		if !strings.Contains(optimized, want) {
			t.Fatalf("保护内容丢失 %q：%q", want, optimized)
		}
	}
	if res.Stats.OriginalTokens < res.Stats.OptimizedTokens {
		t.Fatalf("Token 不应增加：%d -> %d", res.Stats.OriginalTokens, res.Stats.OptimizedTokens)
	}
	if len(res.Fragments) < 3 {
		t.Fatalf("保护片段数量异常：%d", len(res.Fragments))
	}
}

func TestOptimize_EmptyPrompt(t *testing.T) {
	res, err := newEngine().Optimize(context.Background(), &types.PromptRequest{})
	if err != nil {
		t.Fatalf("空 Prompt 不应报错：%v", err)
	}
	if res.Status != types.StatusSkipped {
		t.Fatalf("空 Prompt 状态应为 skipped，实际 %s", res.Status)
	}
	if len(res.OptimizedMessages) != 0 {
		t.Fatal("空 Prompt 不应产生消息")
	}
}

func TestOptimize_OnlySystem(t *testing.T) {
	content := "你是助手。  请保持   简洁。"
	res, err := newEngine().Optimize(context.Background(), &types.PromptRequest{
		Messages: []types.Message{{Role: "system", Content: content}},
	})
	if err != nil {
		t.Fatalf("优化失败：%v", err)
	}
	if res.Status != types.StatusSkipped {
		t.Fatalf("System 默认受保护，状态应为 skipped，实际 %s", res.Status)
	}
	if res.OptimizedMessages[0].Content != content {
		t.Fatalf("System 内容不应被改写：%q", res.OptimizedMessages[0].Content)
	}
}

func TestOptimize_CompressHistory(t *testing.T) {
	long := "历史日志 " + strings.Repeat("重复日志内容", 80) + " 编号 998877 结束"
	messages := []types.Message{
		{Role: "user", Content: long},
		{Role: "assistant", Content: "收到。"},
		{Role: "user", Content: "第二个问题"},
		{Role: "assistant", Content: "第二个回答"},
		{Role: "user", Content: "当前问题"},
	}

	res, err := newEngine().Optimize(context.Background(), &types.PromptRequest{
		Messages: messages,
		Options: types.Options{
			CompressHistory:    true,
			KeepRecentMessages: 4,
		},
	})
	if err != nil {
		t.Fatalf("优化失败：%v", err)
	}
	if res.Status != types.StatusSucceeded {
		t.Fatalf("状态应为 succeeded，实际 %s（warnings=%v）", res.Status, res.Warnings)
	}
	if res.Stats.CompressedMessages == 0 {
		t.Fatal("应至少压缩 1 条历史消息")
	}
	first := res.OptimizedMessages[0].Content
	if !strings.Contains(first, "998877") {
		t.Fatalf("历史消息中的保护数字丢失：%q", first)
	}
	if utf8.RuneCountInString(first) >= utf8.RuneCountInString(long) {
		t.Fatalf("历史消息未变短：%d -> %d", utf8.RuneCountInString(long), utf8.RuneCountInString(first))
	}
	if res.OptimizedMessages[4].Content != "当前问题" {
		t.Fatal("最近消息不应被改写")
	}
}

func TestOptimize_RollbackWhenTooAggressive(t *testing.T) {
	content := "你好    世界"
	res, err := newEngine().Optimize(context.Background(), &types.PromptRequest{
		Messages: []types.Message{{Role: "user", Content: content}},
		Options:  types.Options{MinSizeRatio: 1},
	})
	if err != nil {
		t.Fatalf("优化失败：%v", err)
	}
	if res.Status != types.StatusRolledBack {
		t.Fatalf("过度压缩应回滚，实际状态 %s", res.Status)
	}
	if res.OptimizedMessages[0].Content != content {
		t.Fatalf("回滚后应返回原始 Prompt：%q", res.OptimizedMessages[0].Content)
	}
	if !strings.Contains(res.RollbackReason, "size_ratio") {
		t.Fatalf("回滚原因应包含 size_ratio：%q", res.RollbackReason)
	}
}

func TestOptimize_ProtectedZeroLoss(t *testing.T) {
	cases := []struct {
		name     string
		content  string
		options  types.Options
		expected []string
	}{
		{
			name:     "代码块与数字",
			content:  "请执行：\n```bash\ngo test ./... 2>&1\n```\n共 128 个用例。",
			expected: []string{"go test ./... 2>&1", "128"},
		},
		{
			name:     "URL 与日期",
			content:  "文档 https://example.com/v1/guide 于 2026-11-18 更新。",
			expected: []string{"https://example.com/v1/guide", "2026-11-18"},
		},
		{
			name:     "变量名与接口路径",
			content:  "在 chatService.Run 中请求 POST /api/v1/models 接口。",
			expected: []string{"chatService", "/api/v1/models"},
		},
		{
			name:     "金额与版本",
			content:  "费用 ￥128.50，版本 v2.0.1 生效。",
			expected: []string{"￥128.50", "v2.0.1"},
		},
		{
			name:     "显式保护段",
			content:  "开头 <!-- PROTECTED -->关键配置: enable=true<!-- /PROTECTED --> 结束",
			expected: []string{"关键配置: enable=true"},
		},
		{
			name:     "文件名与 UUID",
			content:  "修改 config.yaml 并核对 5d6ad547-911c-4d40-95fa-ed43bc03603e。",
			expected: []string{"config.yaml", "5d6ad547-911c-4d40-95fa-ed43bc03603e"},
		},
		{
			name:     "JSON Schema",
			content:  `{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}`,
			expected: []string{`"properties"`, `"required"`},
		},
		{
			name:     "自定义关键词",
			content:  "密钥 sk-abc-123 请勿泄露，  同时保持简洁。",
			options:  types.Options{ProtectKeywords: []string{"sk-abc-123"}},
			expected: []string{"sk-abc-123"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := newEngine().Optimize(context.Background(), &types.PromptRequest{
				Messages: []types.Message{{Role: "user", Content: tc.content}},
				Options:  tc.options,
			})
			if err != nil {
				t.Fatalf("优化失败：%v", err)
			}
			got := res.OptimizedMessages[0].Content
			for _, want := range tc.expected {
				if !strings.Contains(got, want) {
					t.Fatalf("保护内容 %q 丢失：%q", want, got)
				}
			}
		})
	}
}

func TestValidate_DetectsMissingFragment(t *testing.T) {
	original := &types.PromptRequest{
		Messages: []types.Message{{Role: "user", Content: "调用 chatService 处理 128 条"}},
	}
	optimized := &types.OptimizedPrompt{
		OptimizedMessages: []types.Message{{Role: "user", Content: "处理 128 条"}},
	}

	res, err := newEngine().Validate(context.Background(), optimized, original)
	if err != nil {
		t.Fatalf("验证失败：%v", err)
	}
	if res.Passed {
		t.Fatal("丢失保护片段时应验证失败")
	}
}

func TestGetOptimization_NoStore(t *testing.T) {
	_, err := newEngine().GetOptimization(context.Background(), "00000000-0000-0000-0000-000000000000")
	if err == nil {
		t.Fatal("无记录仓库时应返回错误")
	}
}
