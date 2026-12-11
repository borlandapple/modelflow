package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	"github.com/modelflow/modelflow/internal/prompt/rewriter"
)

// promptRewriteMetadataKey 是内部元数据键：记录本次 AUTO 请求的改写结果，
// 不发送给上游模型（toProviderRequest 不传 Metadata），仅用于日志/警告与测试断言。
const promptRewriteMetadataKey = "modelflow_prompt_rewrite"

// rawMessagesKey 是 context 键：在 rewriteForAuto 之前保存用户原始消息。
// 复杂度分析（AnalyzeComplexity/ClassifyCodeTask）必须基于原文，否则五段式
// 模板注入的"代码/必须/不得"等词会污染信号，把 trivial 误抬成 simple。
// 用 context 传递而非改 chatAuto/chatAutoStream 签名，避免影响大量既有测试。
type rawMessagesKey struct{}

// withRawMessages 把改写前的原始消息写入 context（浅拷贝一份切片）。
func withRawMessages(ctx context.Context, msgs []gwife.Message) context.Context {
	copied := make([]gwife.Message, len(msgs))
	copy(copied, msgs)
	return context.WithValue(ctx, rawMessagesKey{}, copied)
}

// rawMessagesFrom 读取改写前的原始消息；未注入时返回 nil（回退到改写后文本）。
func rawMessagesFrom(ctx context.Context) []gwife.Message {
	if msgs, ok := ctx.Value(rawMessagesKey{}).([]gwife.Message); ok {
		return msgs
	}
	return nil
}

// promptRewriter 是 ChatService 依赖的结构化改写端口，由 prompt/rewriter.Structured 实现。
type promptRewriter interface {
	Rewrite(ctx context.Context, in rewriter.Input) (*rewriter.Output, error)
}

// SetPromptRewriter 注入结构化改写器；nil 表示关闭。
// timeout 可选，覆盖改写器默认超时（0/未提供表示使用默认值）。
func (s *ChatService) SetPromptRewriter(r promptRewriter, timeout ...time.Duration) {
	s.rewriter = r
	if len(timeout) > 0 && timeout[0] > 0 {
		s.rewriteTimeout = timeout[0]
	}
}

// rewriteForAuto 在 AUTO 路由决策之前把最后一条 user 消息改写为五段式结构化 Prompt。
//
// 约束：
//   - 仅对 model=auto 生效；显式模型调用保持用户原文不动。
//   - 失败/跳过全部降级原文，不返回错误、不阻断路由。
//   - 不改写入参底层切片/map：复制后再替换，避免污染调用方。
//   - 改写结果进入 buildRoutingInput 的 Messages，只用于发给真实模型与成本预估。
//   - 复杂度评分改用 withRawMessages 注入的原文（见 buildRoutingInput 的 AnalysisMessages），
//     避免模板词污染信号判定。
func (s *ChatService) rewriteForAuto(ctx context.Context, req *gwife.ChatRequest) {
	if s == nil || s.rewriter == nil || req == nil {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(req.Model), "auto") {
		return
	}

	userIdx := -1
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(req.Messages[i].Role), "user") {
			userIdx = i
			break
		}
	}
	if userIdx < 0 || strings.TrimSpace(req.Messages[userIdx].Content) == "" {
		return
	}

	var systemParts []string
	for _, m := range req.Messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if (role == "system" || role == "developer") && strings.TrimSpace(m.Content) != "" {
			systemParts = append(systemParts, m.Content)
		}
	}

	out, err := s.rewriter.Rewrite(ctx, rewriter.Input{
		RequestID:     req.RequestID,
		TenantID:      req.TenantID,
		RawPrompt:     req.Messages[userIdx].Content,
		SystemContext: strings.Join(systemParts, "\n"),
		Timeout:       s.rewriteTimeout,
	})
	if err != nil {
		slog.Warn("structured prompt rewrite unavailable, keeping original prompt",
			"request_id", req.RequestID, "error", err)
		s.setRewriteMetadata(req, map[string]any{"status": "skipped", "reason": "unavailable"})
		return
	}
	if out == nil || !out.Succeeded {
		reason := "unknown"
		if out != nil && out.SkipReason != "" {
			reason = out.SkipReason
		}
		slog.Warn("structured prompt rewrite skipped, keeping original prompt",
			"request_id", req.RequestID, "reason", reason,
			"details", strings.Join(outWarnings(out), "; "))
		s.setRewriteMetadata(req, map[string]any{"status": "skipped", "reason": reason})
		return
	}

	messages := make([]gwife.Message, len(req.Messages))
	copy(messages, req.Messages)
	messages[userIdx].Content = out.Structured
	req.Messages = messages

	s.setRewriteMetadata(req, map[string]any{
		"status":     "succeeded",
		"model":      out.Model,
		"latency_ms": out.LatencyMs,
		"cost":       out.Cost,
		"warnings":   out.Warnings,
	})
	slog.Info("structured prompt rewrite applied",
		"request_id", req.RequestID,
		"model", out.Model,
		"latency_ms", out.LatencyMs,
		"cost", out.Cost,
	)
}

// setRewriteMetadata 复制原 metadata 后写入改写标记，避免修改调用方共享的 map。
func (s *ChatService) setRewriteMetadata(req *gwife.ChatRequest, value map[string]any) {
	metadata := make(map[string]any, len(req.Metadata)+1)
	for k, v := range req.Metadata {
		metadata[k] = v
	}
	metadata[promptRewriteMetadataKey] = value
	req.Metadata = metadata
}

// outWarnings 安全读取改写告警（out 可能为 nil）。
func outWarnings(out *rewriter.Output) []string {
	if out == nil {
		return nil
	}
	return out.Warnings
}

// promptRewriteWarning 生成用户可见的改写提示；未改写或改写失败返回空串。
func promptRewriteWarning(metadata map[string]any) string {
	value, ok := metadata[promptRewriteMetadataKey].(map[string]any)
	if !ok || value["status"] != "succeeded" {
		return ""
	}
	model := strings.TrimSpace(fmt.Sprint(value["model"]))
	if model == "" || model == "<nil>" {
		return "prompt structured by local model"
	}
	return "prompt structured by local model " + model
}
