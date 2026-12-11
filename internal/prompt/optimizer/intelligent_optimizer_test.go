package optimizer

import (
	"context"
	"strings"
	"testing"

	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
	"github.com/modelflow/modelflow/internal/prompt/types"
)

// makeFragments 为一条 user 消息生成模拟保护片段（占位符内容和 intelligent_optimizer 里 buildIntelligentWorking 一致）。
func makeFragments(msgContent string, placeholders ...string) []types.ProtectedFragment {
	out := []types.ProtectedFragment{}
	for i, ph := range placeholders {
		start := strings.Index(msgContent, ph)
		if start < 0 {
			continue
		}
		out = append(out, types.ProtectedFragment{
			ID:           "frag-" + string(rune('a'+i)),
			MessageIndex: 1,
			Type:         "inline_code",
			Start:        start,
			End:          start + len(ph),
			Original:     ph,
			Placeholder:  "⟦MFP-1-I-" + string(rune('0'+i)) + "⟧",
		})
	}
	return out
}

func TestIntelligentOptimizer_NilExecutor(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	opt := NewIntelligentOptimizer(cfg, nil)

	messages := []types.Message{{Role: "user", Content: "hello world"}}
	out := opt.Optimize(context.Background(), "", "", messages, messages, nil, 1000)

	if !out.Stats.Skipped {
		t.Fatalf("nil executor 应跳过，实际 Triggered=%v Skipped=%v", out.Stats.Triggered, out.Stats.Skipped)
	}
	if out.Stats.SkippedReason != "executor_unconfigured" {
		t.Fatalf("跳过原因错误：%q", out.Stats.SkippedReason)
	}
	// 结果必须等于 ruleOptimized，不能被修改。
	if out.OptimizedMessages[0].Content != messages[0].Content {
		t.Fatalf("nil executor 不应修改消息")
	}
}

func TestIntelligentOptimizer_DisabledConfig(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.IntelligentOptimize = false

	execFn := promptiface.OptimizationModelExecutorFunc(func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
		t.Fatal("disabled 时不应调用 executor")
		return nil, nil
	})
	opt := NewIntelligentOptimizer(cfg, execFn)

	messages := []types.Message{{Role: "user", Content: "hello world"}}
	out := opt.Optimize(context.Background(), "", "", messages, messages, nil, 10000)

	if !out.Stats.Skipped || out.Stats.SkippedReason != "disabled" {
		t.Fatalf("应因 disabled 跳过，实际 Skipped=%v Reason=%q", out.Stats.Skipped, out.Stats.SkippedReason)
	}
}

func TestIntelligentOptimizer_BelowTrigger(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.IntelligentOptimize = true
	cfg.IntelligentTriggerTokens = 500

	execFn := promptiface.OptimizationModelExecutorFunc(func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
		t.Fatal("below trigger 时不应调用 executor")
		return nil, nil
	})
	opt := NewIntelligentOptimizer(cfg, execFn)

	messages := []types.Message{{Role: "user", Content: "短文本"}}
	out := opt.Optimize(context.Background(), "", "", messages, messages, nil, 100)

	if !out.Stats.Skipped || out.Stats.SkippedReason != "below_trigger" {
		t.Fatalf("应因 below_trigger 跳过，实际 Skipped=%v Reason=%q", out.Stats.Skipped, out.Stats.SkippedReason)
	}
}

// TestIntelligentOptimizer_Success 是成功路径：模型返回优化后的文本，占位符完整保留。
func TestIntelligentOptimizer_Success(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.IntelligentOptimize = true

	original := []types.Message{{Role: "user", Content: "请   参考 `chat_service.go` 中的 runAgent 逻辑，  然后   回答。"}}
	// 模拟规则优化后版本：空白已压缩，保护片段已被 P04 替换为占位符（注意位置与长度精确匹配）。
	// "请 参考 ⟦MFP-1-I-0⟧ 中的 ⟦MFP-1-I-1⟧ 逻辑，  然后   回答。"
	//  index:  0123456789...
	// "请 参考 " = 4 chars, ⟦MFP-1-I-0⟧ = 16 chars, " 中的 " = 5 chars (index 20..24),
	// ⟦MFP-1-I-1⟧ = 16 chars (index 25..40)
	ruleOpt := []types.Message{{Role: "user", Content: "请 参考 ⟦MFP-1-I-0⟧ 中的 ⟦MFP-1-I-1⟧ 逻辑，  然后   回答。"}}

	fragments := []types.ProtectedFragment{
		{ID: "frag-a", MessageIndex: 1, Type: "inline_code", Start: 4, End: 20, Original: "`chat_service.go`", Placeholder: "⟦MFP-1-I-0⟧"},
		{ID: "frag-b", MessageIndex: 1, Type: "identifier", Start: 25, End: 41, Original: "runAgent", Placeholder: "⟦MFP-1-I-1⟧"},
	}

	// 模拟 executor 成功返回（只改写冗余部分，占位符原样保留）。
	execFn := promptiface.OptimizationModelExecutorFunc(func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
		// 注意：模型可能会重排占位符（智能优化允许重排），但每个占位符必须恰好出现一次。
		optimized := `{"optimized_prompt": "请参考 ⟦MFP-1-I-0⟧ 中的 ⟦MFP-1-I-1⟧ 逻辑后回答。"}`
		return &promptiface.OptimizationResult{
			Content:         optimized,
			InputTokens:     120,
			OutputTokens:    40,
			TotalTokens:     160,
			Cost:            0.001,
			ExternalModelID: "ollama/qwen2.5:7b",
		}, nil
	})
	opt := NewIntelligentOptimizer(cfg, execFn)

	out := opt.Optimize(context.Background(), "", "", original, ruleOpt, fragments, 800)

	if !out.Stats.Triggered {
		t.Fatalf("应触发智能优化")
	}
	if out.Stats.Status != "succeeded" {
		t.Fatalf("应 succeeded，实际 Status=%q Warnings=%v", out.Stats.Status, out.Warnings)
	}
	if out.Stats.InputTokens == 0 || out.Stats.OutputTokens == 0 {
		t.Fatalf("应记录模型调用 token，实际 input=%d output=%d", out.Stats.InputTokens, out.Stats.OutputTokens)
	}
	restored := out.OptimizedMessages[0].Content
	if !strings.Contains(restored, "`chat_service.go`") {
		t.Fatalf("应恢复 `chat_service.go`，实际 %q", restored)
	}
	if !strings.Contains(restored, "runAgent") {
		t.Fatalf("应恢复 runAgent，实际 %q", restored)
	}
}

// TestIntelligentOptimizer_ExecutorError 模拟模型不可用 / 超时：自动降级到规则优化版本。
func TestIntelligentOptimizer_ExecutorError(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.IntelligentOptimize = true

	original := []types.Message{{Role: "user", Content: "hello world"}}
	ruleOpt := []types.Message{{Role: "user", Content: "hello"}}

	execFn := promptiface.OptimizationModelExecutorFunc(func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
		return nil, context.DeadlineExceeded
	})
	opt := NewIntelligentOptimizer(cfg, execFn)

	out := opt.Optimize(context.Background(), "", "", original, ruleOpt, nil, 800)

	if !out.Stats.Triggered {
		t.Fatalf("应触发")
	}
	if out.Stats.Status != "failed" {
		t.Fatalf("Status 应为 failed，实际 %q", out.Stats.Status)
	}
	// 关键：结果不应被模型调用污染，应返回 ruleOptimized。
	if out.OptimizedMessages[0].Content != ruleOpt[0].Content {
		t.Fatalf("失败时应返回规则优化版本")
	}
}

// TestIntelligentOptimizer_TokenInflation 模型返回的优化结果 Token 反而增加 >10% → 回滚。
func TestIntelligentOptimizer_TokenInflation(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.IntelligentOptimize = true

	original := []types.Message{{Role: "user", Content: "短请求"}}
	ruleOpt := []types.Message{{Role: "user", Content: "短"}}
	longText := strings.Repeat("非常详细的描述性文字和大量冗余内容导致Token膨胀 ", 50)

	execFn := promptiface.OptimizationModelExecutorFunc(func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
		optimized := `{"optimized_prompt": "` + longText + `"}`
		return &promptiface.OptimizationResult{Content: optimized, InputTokens: 200, OutputTokens: 2000}, nil
	})
	opt := NewIntelligentOptimizer(cfg, execFn)

	out := opt.Optimize(context.Background(), "", "", original, ruleOpt, nil, 800)

	if out.Stats.Status != "rolled_back" {
		t.Fatalf("Token 膨胀应 rolled_back，实际 %q", out.Stats.Status)
	}
	// 回滚后应回到规则优化版本。
	if out.OptimizedMessages[0].Content != ruleOpt[0].Content {
		t.Fatalf("回滚后应返回规则优化版本")
	}
}

// TestIntelligentOptimizer_PlaceholderLost 模型弄丢了保护占位符 → 回滚。
func TestIntelligentOptimizer_PlaceholderLost(t *testing.T) {
	cfg := types.DefaultRuleConfig()
	cfg.IntelligentOptimize = true

	original := []types.Message{{Role: "user", Content: "请   参考 `chat_service.go` 中的 runAgent 逻辑。"}}
	ruleOpt := []types.Message{{Role: "user", Content: "请 参考 ⟦MFP-1-I-0⟧ 中的 ⟦MFP-1-I-1⟧ 逻辑。"}}
	fragments := []types.ProtectedFragment{
		{ID: "frag-a", MessageIndex: 1, Start: 4, End: 4 + len("⟦MFP-1-I-0⟧"), Original: "`chat_service.go`", Placeholder: "⟦MFP-1-I-0⟧"},
		{ID: "frag-b", MessageIndex: 1, Start: 18, End: 18 + len("⟦MFP-1-I-1⟧"), Original: "runAgent", Placeholder: "⟦MFP-1-I-1⟧"},
	}

	// 模型返回时把占位符都丢了（把 Protected 片段改写了）。
	execFn := promptiface.OptimizationModelExecutorFunc(func(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
		return &promptiface.OptimizationResult{
			Content: `{"optimized_prompt": "请参考 chat service go 中的 run agent 逻辑。"}`,
		}, nil
	})
	opt := NewIntelligentOptimizer(cfg, execFn)

	out := opt.Optimize(context.Background(), "", "", original, ruleOpt, fragments, 800)

	if out.Stats.Status != "rolled_back" && out.Stats.Status != "failed" {
		t.Fatalf("占位符丢失应回滚/失败，实际 Status=%q", out.Stats.Status)
	}
}
