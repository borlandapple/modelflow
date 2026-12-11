package adapter

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	prompttypes "github.com/modelflow/modelflow/internal/prompt/types"
	"github.com/modelflow/modelflow/pkg/tokenizer"
)

// Transformer 是 Phase 1 模型适配器。
//
// 设计原则（来自 docs/05-prompt/06-模型适配引擎设计.md 1.3 节）：
//  1. 能力驱动，不是厂商名称驱动
//  2. 只转换必要内容
//  3. 不通过转换伪造能力
//  4. 原始请求不可变
//  5. 转换必须可验证
type Transformer struct {
	caps     Capabilities
	options  AdaptationOptions
	resolver CapabilityResolver
}

// NewTransformer 创建模型适配器。
//
// caps 是目标模型的能力集；resolver 可选，未传目标能力时用于运行时查能力。
func NewTransformer(caps Capabilities, options AdaptationOptions, resolver CapabilityResolver) *Transformer {
	return &Transformer{
		caps:     caps,
		options:  options,
		resolver: resolver,
	}
}

// Transform 执行适配。
//
// input 是优化后的 Prompt（P04/P05 已经处理完），
// target 是目标模型的能力（若为零值则使用 Transformer 构造时的能力集）。
//
// 执行顺序：
//  1. 能力检查 → 不兼容则 reject / degrade
//  2. safe 策略的规范化（内容空白清理）
//  3. 生成 Result（含 Token 估算 + 耗时）
//
// 不会修改传入的 original 指针。
func (t *Transformer) Transform(original *prompttypes.PromptRequest, target Capabilities) Result {
	start := time.Now()
	if original == nil {
		return Result{Status: StatusRejected, RejectReason: "nil original prompt"}
	}

	caps := target
	if caps.IsZero() {
		caps = t.caps
	}
	if caps.IsZero() && t.resolver != nil {
		if resolved, ok := t.resolver.Resolve(original.ProviderType, original.ModelID); ok {
			caps = resolved
		}
	}

	res := Result{Status: StatusUnchanged, TokenAccuracy: "estimated"}

	// Step 1: 能力兼容性检查
	if check := t.checkCompatibility(original, caps); !check.pass {
		if t.options.StrictMode {
			res.Status = StatusRejected
			res.RejectReason = strings.Join(check.reasons, "；")
			res.DurationMs = time.Since(start).Milliseconds()
			return res
		}
		// 非严格模式：降级处理
		res.Status = StatusDegraded
		res.Warnings = append(res.Warnings, check.reasons...)
		res.Operations = append(res.Operations, Operation{
			Type:         OpRejectUnsupported,
			TargetPath:   "",
			Reason:       "目标模型不支持某些能力，以降级模式继续",
			SemanticRisk: true,
			Authorized:   false,
		})
	}

	// Step 2: safe 策略的内容规范化
	adapted := t.normalizeContent(original, &res)

	// Step 3: 按目标模型风格渲染（自动选型，Tools 原样透传）
	rendered := Render(adapted, StyleOptions{Style: DetectStyle(original.ProviderType, original.ModelID)})
	res.Rendered = &rendered
	res.Warnings = append(res.Warnings, rendered.Warnings...)

	res.InputTokensBefore = estimateTokens(original)
	res.InputTokensAfter = estimateTokens(adapted)
	if res.InputTokensBefore != res.InputTokensAfter {
		res.Status = StatusAdapted
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

// checkCompatibility 检查原始请求与目标模型能力是否兼容。
func (t *Transformer) checkCompatibility(req *prompttypes.PromptRequest, caps Capabilities) struct {
	pass    bool
	reasons []string
} {
	out := struct {
		pass    bool
		reasons []string
	}{pass: true}

	// Role 检查
	for i, m := range req.Messages {
		switch m.Role {
		case prompttypes.RoleDeveloper:
			if !caps.DeveloperRole {
				out.pass = false
				out.reasons = append(out.reasons,
					"目标模型不支持 developer role（消息 "+itoa(i)+"）")
			}
		case prompttypes.RoleSystem:
			if !caps.SystemRole {
				out.pass = false
				out.reasons = append(out.reasons,
					"目标模型不支持 system role（消息 "+itoa(i)+"）")
			}
		}
	}

	// Chat Completion 检查：只有显式标记 unsupported 才拒绝（缺省仍按兼容默认处理）。
	if caps.State("chat_completion") == CapabilityUnsupported && len(req.Messages) > 0 {
		out.pass = false
		out.reasons = append(out.reasons, "目标模型不支持 Chat Completion，但请求包含 "+itoa(len(req.Messages))+" 条消息")
	}

	// Tool Calling 检查
	if len(req.Tools) > 0 && !caps.Available("tool_calling") {
		out.pass = false
		out.reasons = append(out.reasons, "目标模型不支持 Tool Calling，但请求包含 "+itoa(len(req.Tools))+" 个 Tool Definition")
	}
	if len(req.ToolChoice) > 0 && !caps.Available("tool_calling") {
		out.pass = false
		out.reasons = append(out.reasons, "目标模型不支持 Tool Calling，但请求指定了 tool_choice")
	}

	// 上下文窗口检查：预留输出 Token 后仍超窗则拒绝，不允许静默截断。
	if caps.MaxContextTokens > 0 {
		reserved := caps.MaxOutputTokens
		if reserved < 0 {
			reserved = 0
		}
		if need := estimateTokens(req) + reserved; need > caps.MaxContextTokens {
			out.pass = false
			out.reasons = append(out.reasons, "输入估算 "+itoa64(need)+" Token 超出目标模型窗口 "+itoa64(caps.MaxContextTokens))
		}
	}

	return out
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}

// normalizeContent 在 safe 策略下做无语义损失的规范化。
//
// 当前 Phase 1 只做：行尾空白清理、连续空行合并。
// 不修改 Role、不修改 Tool Schema、不合并/拆分消息。
func (t *Transformer) normalizeContent(req *prompttypes.PromptRequest, res *Result) *prompttypes.PromptRequest {
	// 深拷贝，避免修改调用方
	out := *req
	out.Messages = make([]prompttypes.Message, len(req.Messages))
	copy(out.Messages, req.Messages)

	changed := false
	for i := range out.Messages {
		m := &out.Messages[i]
		if needsContentNormalize(m.Content) {
			m.Content = normalizeWhitespace(m.Content)
			changed = true
			res.Operations = append(res.Operations, Operation{
				Type:         OpNormalizeContent,
				TargetPath:   "messages[" + itoa(i) + "].content",
				Reason:       "安全清理冗余空白（无语义损失）",
				SemanticRisk: false,
				Authorized:   true,
			})
		}
	}

	if changed {
		res.Status = StatusAdapted
	}
	return &out
}

// needsContentNormalize 粗检一下是否真的有空白问题，避免无谓拷贝。
func needsContentNormalize(s string) bool {
	return strings.ContainsAny(s, "\r") || strings.Contains(s, "  ") || strings.Contains(s, "\n\n\n")
}

// normalizeWhitespace 清理行尾空白、CRLF→LF、连续空行合并。
// 注意：不清理 Markdown 表格/代码块内的结构性空白，避免破坏格式。
func normalizeWhitespace(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		// 只清理行尾空白，保留 Markdown 缩进。
		lines[i] = strings.TrimRight(line, " \t")
	}
	out := strings.Join(lines, "\n")
	// 连续 3+ 空行合并成 2 行。
	for strings.Contains(out, "\n\n\n") {
		out = strings.ReplaceAll(out, "\n\n\n", "\n\n")
	}
	return out
}

// estimateTokens 估算 Prompt 的 Token 数（Phase 1 只做通用估算）。
func estimateTokens(req *prompttypes.PromptRequest) int64 {
	var total int64
	for _, m := range req.Messages {
		total += int64(tokenizer.EstimateText(m.Content)) + 4 // 每条消息 ~4 overhead
	}
	if len(req.Tools) > 0 {
		toolsJSON, _ := json.Marshal(req.Tools)
		total += int64(tokenizer.EstimateText(string(toolsJSON)))
	}
	return total
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
