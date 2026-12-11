// Package rewriter 把用户输入的口语化 Prompt 改写为五段式结构化 Prompt。
//
// 与 optimizer.IntelligentOptimizer 的区别：
//   - 目标是"补全结构、明确角色/约束/格式"，不是压缩去冗余；
//   - 不回滚 Token 增长（结构化必然比原始输入更长）；
//   - 在 AUTO 路由决策之前执行，改写后的消息同时进入复杂度评分与真实模型调用；
//   - 模型调用失败/解析失败一律降级原文，绝不阻断主链路。
package rewriter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
)

// 五个固定段落，顺序与用户示例一致。
const (
	SectionRole        = "角色设定"
	SectionTask        = "任务目标"
	SectionContext     = "上下文信息"
	SectionConstraints = "约束条件"
	SectionFormat      = "输出格式"
)

var sectionOrder = []string{SectionRole, SectionTask, SectionContext, SectionConstraints, SectionFormat}

// 默认调用参数。
const (
	DefaultMaxTokens      = 1024
	DefaultTemperature    = 0.1
	DefaultTimeout        = 15 * time.Second
	DefaultMaxInputChars  = 12000
	minStructuredSections = 3
)

// Input 是一次结构化改写的输入。
type Input struct {
	RequestID string
	TenantID  string
	// RawPrompt 是用户最后一条 user 消息（待改写主体）。
	RawPrompt string
	// SystemContext 是已有 system/developer 指令，仅作为改写参考。
	SystemContext string
	// ModelHint 指定改写模型；空串时优先选择本地模型。
	ModelHint     string
	MaxTokens     int
	Temperature   float64
	Timeout       time.Duration
	MaxInputChars int
}

// Output 是一次结构化改写的结果。Succeeded=false 时 Structured 为空，
// 调用方必须降级使用原始消息；SkipReason 说明降级原因。
type Output struct {
	Structured       string
	ModelContent     string
	Succeeded        bool
	SkipReason       string
	Warnings         []string
	Model            string
	PromptTokens     int
	CompletionTokens int
	Cost             float64
	LatencyMs        int64
}

// Structured 使用本地辅助模型执行结构化改写。
type Structured struct {
	executor promptiface.OptimizationModelExecutor
}

// New 创建结构化改写器；executor 为 nil 时 Rewrite 返回错误。
func New(executor promptiface.OptimizationModelExecutor) *Structured {
	return &Structured{executor: executor}
}

// Rewrite 尝试把原始输入改写为五段式结构化 Prompt。
// 除 executor 未配置外，所有失败都通过 Output.Succeeded=false 表达，不返回 error。
func (r *Structured) Rewrite(ctx context.Context, in Input) (*Output, error) {
	out := &Output{}
	if r == nil || r.executor == nil {
		return nil, errors.New("structured prompt rewriter unavailable: no optimization executor")
	}

	raw := strings.TrimSpace(in.RawPrompt)
	if raw == "" {
		out.SkipReason = "empty_input"
		return out, nil
	}
	maxChars := in.MaxInputChars
	if maxChars <= 0 {
		maxChars = DefaultMaxInputChars
	}
	if len([]rune(raw)) > maxChars {
		out.SkipReason = "input_too_large"
		return out, nil
	}

	// 代码片段用占位符隔离，防止模型摘要/改写后丢失原文代码与数值。
	protectedUser, blocks := protectCodeBlocks(raw, 0)
	protectedSystem, systemBlocks := protectCodeBlocks(in.SystemContext, len(blocks))
	blocks = append(blocks, systemBlocks...)

	maxTokens := in.MaxTokens
	if maxTokens <= 0 {
		maxTokens = DefaultMaxTokens
	}
	temp := in.Temperature
	if temp <= 0 {
		temp = DefaultTemperature
	}
	if temp > 0.2 {
		temp = 0.2
	}

	params := promptiface.OptimizationParams{
		RequestID:    in.RequestID,
		TenantID:     in.TenantID,
		SystemPrompt: structuredSystemPrompt(),
		UserPrompt:   structuredUserPrompt(protectedUser, protectedSystem),
		Mode:         "structured",
		ModelHint:    in.ModelHint,
		MaxTokens:    maxTokens,
		Temperature:  temp,
		PreferLocal:  true, // 明确要求用本地 AI 改写，不产生云模型费用
	}

	timeout := in.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	callCtx := ctx
	if parent, ok := ctx.Deadline(); !ok || time.Until(parent) > timeout {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	start := time.Now()
	res, err := r.executor.ExecuteOptimization(callCtx, params)
	out.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		out.SkipReason = "model_call_failed"
		out.Warnings = append(out.Warnings, "结构化改写模型调用失败: "+err.Error())
		return out, nil
	}
	if res == nil {
		out.SkipReason = "empty_model_result"
		return out, nil
	}

	out.ModelContent = res.Content
	out.Model = res.ExternalModelID
	out.PromptTokens = res.InputTokens
	out.CompletionTokens = res.OutputTokens
	out.Cost = res.Cost

	sections, order, ok := parseStructured(res.Content)
	if !ok {
		out.SkipReason = "parse_failed"
		return out, nil
	}

	structured := renderSections(sections, order)
	structured, missing := restoreCodeBlocks(structured, blocks)
	if len(missing) > 0 {
		structured = appendMissingBlocks(structured, missing)
		out.Warnings = append(out.Warnings,
			fmt.Sprintf("模型遗漏 %d 个代码占位符，已原样追加到末尾", len(missing)))
	}

	out.Structured = structured
	out.Succeeded = true
	return out, nil
}

// structuredSystemPrompt 是固定 System Prompt（V1 模板，版本化时整体替换）。
func structuredSystemPrompt() string {
	return `你是一个 Prompt 结构化改写引擎，不是问答助手。
你的唯一任务：把用户提供的自然语言输入改写为结构化提示词，不要回答用户的问题。

严格按照以下五段输出，标题固定、顺序固定，每段标题独占一行：
(角色设定)
(任务目标)
(上下文信息)
(约束条件)
(输出格式)

硬性规则（以下各条只约束你的改写行为，绝不可作为内容写进输出段落）：
1. 只输出上述五段，每段标题必须与上面完全一致；标题前后不得加编号、星号、井号、冒号或解释文字。
2. 不要用 Markdown 代码块包裹整个结果，不要输出"以下是改写结果"等开场白或结束语。
3. 逐字保留原文中的代码片段、函数名、变量名、文件名、路径、URL、数值、版本号、错误信息、配置键名和所有否定约束；不得概括、翻译、修正或替换。
4. 形如 [[MF_PROTECTED_0]] 的占位符代表用户原文中的代码块，必须原样出现在输出中，且不得改写其中内容。
5. 角色设定：根据任务推断一个具体专业身份；用户已指明身份时必须使用用户的说法。
6. 任务目标：用一句话写清用户真正想让模型完成的工作，不要遗漏动作对象。
7. 上下文信息：只整理用户明确给出的背景、环境、数据与现状；用户没有提供的具体事实不得编造，可写"用户未提供更多背景"。
8. 约束条件：只写用户原文中明确提出的要求与禁止项（例如必须使用的技术、不得修改的逻辑），逐条列出。严禁把本提示词中的任何规则写进输出，包括"保留原文""不得概括/替换""不得凭空添加""用户未提供更多背景"等保真或格式元指令；原文未提及的技术栈、规范、语言也不得凭空添加。
9. 输出格式：写清用户要求的呈现方式（表格/代码块/分点等）与必要字段；用户未指定时，根据任务性质写出具体可执行的输出结构，不要照抄本条规则原文。
10. 输出语言与用户输入语言保持一致；原文是中文则全程中文。

复查：输出段落中若出现"必须保留原文""不得凭空添加""用户未提供更多背景"这类改写器元指令，即为错误，必须删掉后再输出。`
}

func structuredUserPrompt(userPrompt, systemContext string) string {
	var sb strings.Builder
	sb.WriteString("请改写下面的用户输入，只输出五段结构化提示词：\n")
	sb.WriteString("--- 用户输入开始 ---\n")
	sb.WriteString(userPrompt)
	sb.WriteString("\n--- 用户输入结束 ---\n")
	if strings.TrimSpace(systemContext) != "" {
		sb.WriteString("\n已有系统指令（仅供理解上下文，关键约束请融入“约束条件”，不要重复输出原文）：\n")
		sb.WriteString("--- 系统指令开始 ---\n")
		sb.WriteString(systemContext)
		sb.WriteString("\n--- 系统指令结束 ---\n")
	}
	return sb.String()
}

var codeBlockRE = regexp.MustCompile("(?s)```.*?```")

// protectCodeBlocks 用顺序占位符替换 fenced code block，返回占位后的文本与原始块。
func protectCodeBlocks(text string, start int) (string, []string) {
	var blocks []string
	masked := codeBlockRE.ReplaceAllStringFunc(text, func(m string) string {
		placeholder := fmt.Sprintf("[[MF_PROTECTED_%d]]", start+len(blocks))
		blocks = append(blocks, m)
		return placeholder
	})
	return masked, blocks
}

// restoreCodeBlocks 还原占位符；返回模型输出中缺失的块。
func restoreCodeBlocks(text string, blocks []string) (string, []string) {
	var missing []string
	for i, block := range blocks {
		placeholder := fmt.Sprintf("[[MF_PROTECTED_%d]]", i)
		if strings.Contains(text, placeholder) {
			text = strings.ReplaceAll(text, placeholder, block)
		} else {
			missing = append(missing, block)
		}
	}
	return text, missing
}

func appendMissingBlocks(text string, blocks []string) string {
	var sb strings.Builder
	sb.WriteString(strings.TrimRight(text, "\n"))
	sb.WriteString("\n\n(原文代码片段)\n")
	for _, block := range blocks {
		sb.WriteString(block)
		sb.WriteString("\n")
	}
	return sb.String()
}

// parseStructured 解析模型输出，兼容纯文本五段式与 JSON map。
// 校验：至少 3 个非空段落且"任务目标"非空，否则认为解析失败。
func parseStructured(text string) (map[string]string, []string, bool) {
	sections := make(map[string]string)
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, nil, false
	}

	if obj, err := parseJSONObject(trimmed); err == nil && obj != nil {
		for key, value := range obj {
			name := normalizeHeading(key)
			if !isSection(name) {
				continue
			}
			if s := stringifyValue(value); s != "" {
				sections[name] = s
			}
		}
		if validSections(sections) {
			return sections, sectionOrder, true
		}
	}

	current := ""
	buffers := make(map[string][]string)
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		heading := normalizeHeading(line)
		if isSection(heading) {
			current = heading
			continue
		}
		if current == "" || strings.HasPrefix(line, "```") {
			continue
		}
		buffers[current] = append(buffers[current], line)
	}
	for _, name := range sectionOrder {
		sections[name] = strings.TrimSpace(strings.Join(buffers[name], "\n"))
	}
	if !validSections(sections) {
		return nil, nil, false
	}
	return sections, sectionOrder, true
}

func parseJSONObject(text string) (map[string]any, error) {
	// 模型偶尔会用代码块包裹 JSON；先剥掉围栏再解析。
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```JSON")
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimSuffix(text, "```")
		text = strings.TrimSpace(text)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(text), &obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func stringifyValue(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			if s := stringifyValue(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

func normalizeHeading(line string) string {
	s := strings.TrimSpace(line)
	s = strings.Trim(s, "`*# \t")
	s = strings.Trim(s, "()（）")
	s = strings.TrimRight(s, "：: \t")
	s = strings.Trim(s, "`*# \t")
	return s
}

func isSection(name string) bool {
	for _, section := range sectionOrder {
		if name == section {
			return true
		}
	}
	return false
}

func validSections(sections map[string]string) bool {
	if strings.TrimSpace(sections[SectionTask]) == "" {
		return false
	}
	nonEmpty := 0
	for _, name := range sectionOrder {
		if strings.TrimSpace(sections[name]) != "" {
			nonEmpty++
		}
	}
	return nonEmpty >= minStructuredSections
}

// renderSections 按标准顺序输出，忽略空段落。
func renderSections(sections map[string]string, _ []string) string {
	var sb strings.Builder
	for _, name := range sectionOrder {
		value := strings.TrimSpace(sections[name])
		if value == "" {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString("(")
		sb.WriteString(name)
		sb.WriteString(")\n")
		sb.WriteString(value)
	}
	return sb.String()
}
