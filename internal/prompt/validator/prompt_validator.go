// Package validator 实现优化后验证与回滚判定。
package validator

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

// Input 是验证器输入。
type Input struct {
	Original        []types.Message
	Optimized       []types.Message
	Fragments       []types.ProtectedFragment
	OriginalTools   []json.RawMessage
	OptimizedTools  []json.RawMessage
	OriginalTokens  int64
	OptimizedTokens int64
	// Target 描述目标模型；零值表示跳过适配后校验。
	Target Target
}

// Target 是适配后验证的目标模型上下文。
type Target struct {
	// Model 是目标模型 ID（仅用于展示与记录）。
	Model string
	// Style 是目标渲染风格：openai / claude / ollama / deepseek / openai_compatible。
	Style string
	// MaxContextTokens 是目标模型上下文窗口；<=0 表示未知，跳过窗口校验。
	MaxContextTokens int64
	// ReservedOutputTokens 是需要为模型输出预留的 Token。
	ReservedOutputTokens int64
}

// Validator 校验优化结果是否可安全应用。
type Validator struct {
	cfg types.RuleConfig
}

// New 创建验证器。
func New(cfg types.RuleConfig) *Validator {
	return &Validator{cfg: cfg.WithDefaults()}
}

// Validate 执行全部验证项；任一项失败即 passed=false。
func (v *Validator) Validate(in Input) *types.ValidationResult {
	res := &types.ValidationResult{
		Passed:          true,
		OriginalTokens:  in.OriginalTokens,
		OptimizedTokens: in.OptimizedTokens,
		TokenSaved:      in.OriginalTokens - in.OptimizedTokens,
		CheckedAt:       time.Now(),
	}

	res.Checks = append(res.Checks, v.checkStructure(in))
	res.Checks = append(res.Checks, v.checkTools(in))
	res.Checks = append(res.Checks, v.checkJSONSchema(in))
	res.Checks = append(res.Checks, v.checkProtected(in))
	res.Checks = append(res.Checks, v.checkTokenReduction(in))
	res.Checks = append(res.Checks, v.checkSizeRatio(in, res))
	res.Checks = append(res.Checks, v.checkEmptyContent(in))
	res.Checks = append(res.Checks, v.checkRoleAlternation(in))
	res.Checks = append(res.Checks, v.checkTokenWindow(in))
	res.Checks = append(res.Checks, v.checkModelFields(in))

	for _, c := range res.Checks {
		if !c.Passed {
			res.Passed = false
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %s", c.Name, c.Detail))
		}
	}

	removed := 0
	for _, f := range in.Fragments {
		if f.AllowedRemoval {
			removed++
		}
	}
	if removed > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d 个保护片段被显式删除（System 示例代码白名单）", removed))
	}
	return res
}

// checkStructure 角色完整性：消息数量、角色序列与 System 段必须保留。
func (v *Validator) checkStructure(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "role_integrity", Passed: true}
	if len(in.Original) != len(in.Optimized) {
		check.Passed = false
		check.Detail = fmt.Sprintf("消息数量变化：%d -> %d", len(in.Original), len(in.Optimized))
		return check
	}
	for i := range in.Original {
		if types.NormalizeRole(in.Original[i].Role) != types.NormalizeRole(in.Optimized[i].Role) {
			check.Passed = false
			check.Detail = fmt.Sprintf("消息 %d 角色被修改：%s -> %s", i, in.Original[i].Role, in.Optimized[i].Role)
			return check
		}
	}
	systemOriginal := 0
	systemOptimized := 0
	for i := range in.Original {
		if types.NormalizeRole(in.Original[i].Role) == types.RoleSystem {
			systemOriginal++
		}
	}
	for i := range in.Optimized {
		if types.NormalizeRole(in.Optimized[i].Role) != types.RoleSystem {
			continue
		}
		systemOptimized++
		if strings.TrimSpace(in.Original[i].Content) != "" && strings.TrimSpace(in.Optimized[i].Content) == "" {
			check.Passed = false
			check.Detail = fmt.Sprintf("System 消息 %d 被清空", i)
			return check
		}
	}
	if systemOptimized < systemOriginal {
		check.Passed = false
		check.Detail = fmt.Sprintf("System 段丢失：%d -> %d", systemOriginal, systemOptimized)
		return check
	}
	check.Detail = fmt.Sprintf("%d 条消息角色完整", len(in.Optimized))
	return check
}

// checkTools Tool 完整性：数量与内容必须完全一致。
func (v *Validator) checkTools(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "tool_integrity", Passed: true}
	if len(in.OriginalTools) != len(in.OptimizedTools) {
		check.Passed = false
		check.Detail = fmt.Sprintf("Tool 定义数量变化：%d -> %d", len(in.OriginalTools), len(in.OptimizedTools))
		return check
	}
	for i := range in.OriginalTools {
		if string(in.OriginalTools[i]) != string(in.OptimizedTools[i]) {
			check.Passed = false
			check.Detail = fmt.Sprintf("Tool 定义 %d 被修改", i)
			return check
		}
	}
	check.Detail = fmt.Sprintf("%d 个 Tool 定义未修改", len(in.OriginalTools))
	return check
}

// checkProtected 保护片段零丢失。
func (v *Validator) checkProtected(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "protected_fragments", Passed: true}
	if len(in.Fragments) == 0 {
		check.Detail = "无保护片段"
		return check
	}
	missing := 0
	checked := 0
	for _, f := range in.Fragments {
		if f.AllowedRemoval {
			continue
		}
		checked++
		if f.MessageIndex < 0 || f.MessageIndex >= len(in.Optimized) {
			missing++
			continue
		}
		if !strings.Contains(in.Optimized[f.MessageIndex].Content, f.Original) {
			missing++
			if missing <= 3 {
				check.Detail = fmt.Sprintf("消息 %d 丢失保护片段 %q", f.MessageIndex, truncate(f.Original, 40))
			}
		}
	}
	if missing > 0 {
		check.Passed = false
		if check.Detail == "" {
			check.Detail = fmt.Sprintf("%d 个保护片段丢失", missing)
		}
		return check
	}
	check.Detail = fmt.Sprintf("%d 个保护片段完整保留", checked)
	return check
}

// checkTokenReduction 优化后 Token 不得增加。
func (v *Validator) checkTokenReduction(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "token_reduction", Passed: true}
	if in.OptimizedTokens > in.OriginalTokens {
		check.Passed = false
		check.Detail = fmt.Sprintf("Token 增加：%d -> %d", in.OriginalTokens, in.OptimizedTokens)
		return check
	}
	check.Detail = fmt.Sprintf("Token 未增加（%d -> %d）", in.OriginalTokens, in.OptimizedTokens)
	return check
}

// checkSizeRatio 优化后长度不得低于原长度的 MinSizeRatio。
func (v *Validator) checkSizeRatio(in Input, res *types.ValidationResult) types.ValidationCheck {
	check := types.ValidationCheck{Name: "size_ratio", Passed: true}
	orig := totalRunes(in.Original)
	opt := totalRunes(in.Optimized)
	if orig == 0 {
		check.Detail = "原始 Prompt 为空"
		res.SizeRatio = 1
		return check
	}
	res.SizeRatio = float64(opt) / float64(orig)
	if res.SizeRatio < v.cfg.MinSizeRatio {
		check.Passed = false
		check.Detail = fmt.Sprintf("长度比例 %.2f 低于阈值 %.2f", res.SizeRatio, v.cfg.MinSizeRatio)
		return check
	}
	check.Detail = fmt.Sprintf("长度比例 %.2f", res.SizeRatio)
	return check
}

// checkEmptyContent 原本非空的消息不得被清空。
func (v *Validator) checkEmptyContent(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "content_presence", Passed: true}
	for i := range in.Optimized {
		if i >= len(in.Original) {
			break
		}
		if strings.TrimSpace(in.Original[i].Content) != "" && strings.TrimSpace(in.Optimized[i].Content) == "" {
			check.Passed = false
			check.Detail = fmt.Sprintf("消息 %d 内容被清空", i)
			return check
		}
	}
	check.Detail = "无消息被清空"
	return check
}

// checkJSONSchema 校验 Tool Definition 中的 JSON Schema 结构完整、未被破坏。
func (v *Validator) checkJSONSchema(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "json_schema_integrity", Passed: true}
	checked := 0
	for i, raw := range in.OptimizedTools {
		schema, name, err := extractToolSchema(raw)
		if err != nil {
			check.Passed = false
			check.Detail = fmt.Sprintf("Tool 定义 %d 无法解析：%v", i, err)
			return check
		}
		if strings.TrimSpace(name) == "" {
			check.Passed = false
			check.Detail = fmt.Sprintf("Tool 定义 %d 缺少函数名", i)
			return check
		}
		if len(schema) == 0 {
			continue
		}
		if err := validateJSONSchema(schema, 0); err != nil {
			check.Passed = false
			check.Detail = fmt.Sprintf("Tool %q 的 JSON Schema 不合法：%v", name, err)
			return check
		}
		checked++
	}
	check.Detail = fmt.Sprintf("%d 个 Tool Schema 结构完整", checked)
	return check
}

// extractToolSchema 兼容 OpenAI 包装格式与直接函数格式，取出 parameters Schema。
func extractToolSchema(raw json.RawMessage) (map[string]any, string, error) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, "", err
	}
	if fn, ok := obj["function"].(map[string]any); ok {
		name, _ := fn["name"].(string)
		schema, err := schemaFromField(fn["parameters"])
		return schema, name, err
	}
	name, _ := obj["name"].(string)
	schema, err := schemaFromField(obj["parameters"])
	return schema, name, err
}

func schemaFromField(v any) (map[string]any, error) {
	if v == nil {
		return nil, nil
	}
	schema, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("parameters 必须是 JSON 对象")
	}
	return schema, nil
}

var validSchemaTypes = map[string]bool{
	"object": true, "array": true, "string": true,
	"number": true, "integer": true, "boolean": true, "null": true,
}

// validateJSONSchema 递归校验 JSON Schema 的关键约束（防止 Schema 被破坏）。
func validateJSONSchema(schema map[string]any, depth int) error {
	const maxDepth = 32
	if depth > maxDepth {
		return fmt.Errorf("Schema 嵌套超过 %d 层", maxDepth)
	}

	if rawType, ok := schema["type"]; ok {
		switch t := rawType.(type) {
		case string:
			if !validSchemaTypes[t] {
				return fmt.Errorf("非法 type %q", t)
			}
		case []any:
			if len(t) == 0 {
				return fmt.Errorf("type 数组为空")
			}
			for _, item := range t {
				name, ok := item.(string)
				if !ok || !validSchemaTypes[name] {
					return fmt.Errorf("type 数组含非法值 %v", item)
				}
			}
		default:
			return fmt.Errorf("type 必须是字符串或字符串数组")
		}
	}

	if rawEnum, ok := schema["enum"]; ok {
		arr, ok := rawEnum.([]any)
		if !ok || len(arr) == 0 {
			return fmt.Errorf("enum 必须是非空数组")
		}
	}

	properties := map[string]any(nil)
	if rawProps, ok := schema["properties"]; ok {
		props, ok := rawProps.(map[string]any)
		if !ok {
			return fmt.Errorf("properties 必须是对象")
		}
		properties = props
	}

	if rawRequired, ok := schema["required"]; ok {
		arr, ok := rawRequired.([]any)
		if !ok {
			return fmt.Errorf("required 必须是数组")
		}
		for _, item := range arr {
			name, ok := item.(string)
			if !ok {
				return fmt.Errorf("required 元素必须是字符串")
			}
			if properties != nil {
				if _, exists := properties[name]; !exists {
					return fmt.Errorf("required 字段 %q 未在 properties 中声明", name)
				}
			}
		}
	}

	for name, rawSub := range properties {
		sub, ok := rawSub.(map[string]any)
		if !ok {
			return fmt.Errorf("properties.%s 必须是对象", name)
		}
		if err := validateJSONSchema(sub, depth+1); err != nil {
			return fmt.Errorf("properties.%s: %w", name, err)
		}
	}

	if rawItems, ok := schema["items"]; ok {
		items, ok := rawItems.(map[string]any)
		if !ok {
			return fmt.Errorf("items 必须是对象")
		}
		if err := validateJSONSchema(items, depth+1); err != nil {
			return fmt.Errorf("items: %w", err)
		}
	}

	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		rawCombo, ok := schema[key]
		if !ok {
			continue
		}
		arr, ok := rawCombo.([]any)
		if !ok || len(arr) == 0 {
			return fmt.Errorf("%s 必须是非空数组", key)
		}
		for i, item := range arr {
			sub, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("%s[%d] 必须是对象", key, i)
			}
			if err := validateJSONSchema(sub, depth+1); err != nil {
				return fmt.Errorf("%s[%d]: %w", key, i, err)
			}
		}
	}

	if rawRef, ok := schema["$ref"]; ok {
		ref, ok := rawRef.(string)
		if !ok || strings.TrimSpace(ref) == "" {
			return fmt.Errorf("$ref 必须是非空字符串")
		}
	}
	return nil
}

// checkRoleAlternation 校验对话角色交替合法且未被破坏。
func (v *Validator) checkRoleAlternation(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "role_alternation", Passed: true}
	last := ""
	turns := 0
	for i, m := range in.Optimized {
		switch role := types.NormalizeRole(m.Role); role {
		case types.RoleSystem, types.RoleDeveloper:
			continue
		case types.RoleTool:
			// tool 结果必须跟在 assistant（或同批 tool 结果）之后；随后允许 assistant 回复。
			if last != types.RoleAssistant && last != types.RoleTool {
				check.Passed = false
				check.Detail = fmt.Sprintf("消息 %d 是 tool，但前一条对话消息不是 assistant", i)
				return check
			}
			last = types.RoleTool
		case types.RoleUser, types.RoleAssistant:
			if role == last {
				check.Passed = false
				check.Detail = fmt.Sprintf("消息 %d 出现连续 %s 角色", i, role)
				return check
			}
			last = role
			turns++
		default:
			check.Passed = false
			check.Detail = fmt.Sprintf("消息 %d 角色未知：%q", i, m.Role)
			return check
		}
	}
	check.Detail = fmt.Sprintf("%d 轮对话角色交替合法", turns)
	return check
}

// checkTokenWindow 校验适配后 Token 不超过目标模型可用窗口。
func (v *Validator) checkTokenWindow(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "token_window", Passed: true}
	window := in.Target.MaxContextTokens
	if window <= 0 {
		check.Detail = "未指定目标模型上下文窗口，跳过"
		return check
	}

	margin := int64(float64(window) * 0.05)
	if margin < 256 {
		margin = 256
	}
	budget := window - in.Target.ReservedOutputTokens - margin
	if budget <= 0 {
		check.Passed = false
		check.Detail = fmt.Sprintf("窗口 %d 扣除输出预留 %d 与安全余量 %d 后无可用预算",
			window, in.Target.ReservedOutputTokens, margin)
		return check
	}
	if in.OptimizedTokens > budget {
		check.Passed = false
		check.Detail = fmt.Sprintf("适配后 Token %d 超出可用预算 %d（窗口 %d，输出预留 %d，安全余量 %d）",
			in.OptimizedTokens, budget, window, in.Target.ReservedOutputTokens, margin)
		return check
	}
	check.Detail = fmt.Sprintf("适配后 Token %d 在可用预算 %d 内", in.OptimizedTokens, budget)
	return check
}

// checkModelFields 校验适配结果符合目标模型 API 的角色与特有字段要求。
func (v *Validator) checkModelFields(in Input) types.ValidationCheck {
	check := types.ValidationCheck{Name: "model_specific_fields", Passed: true}
	style := strings.ToLower(strings.TrimSpace(in.Target.Style))
	if style == "" {
		check.Detail = "未指定目标模型风格，跳过"
		return check
	}

	switch style {
	case "openai", "deepseek", "openai_compatible":
	case "claude":
		systemCount := 0
		for i, m := range in.Optimized {
			switch types.NormalizeRole(m.Role) {
			case types.RoleDeveloper:
				check.Passed = false
				check.Detail = fmt.Sprintf("Claude 风格不支持 developer role（消息 %d）", i)
				return check
			case types.RoleSystem:
				systemCount++
				if i != 0 {
					check.Passed = false
					check.Detail = fmt.Sprintf("Claude 要求 system 消息位于首位（消息 %d）", i)
					return check
				}
			}
		}
		if systemCount > 1 {
			check.Passed = false
			check.Detail = fmt.Sprintf("Claude 仅支持一条 system 消息，实际 %d 条", systemCount)
			return check
		}
	case "ollama":
		for i, m := range in.Optimized {
			if types.NormalizeRole(m.Role) == types.RoleDeveloper {
				check.Passed = false
				check.Detail = fmt.Sprintf("Ollama 风格不支持 developer role（消息 %d）", i)
				return check
			}
		}
	default:
		check.Passed = false
		check.Detail = fmt.Sprintf("未知目标模型风格：%q", style)
		return check
	}

	for i, m := range in.Optimized {
		if types.NormalizeRole(m.Role) == types.RoleUnknown {
			check.Passed = false
			check.Detail = fmt.Sprintf("消息 %d 角色未知：%q", i, m.Role)
			return check
		}
		if m.ReasoningContent == "" {
			continue
		}
		if style != "deepseek" {
			check.Passed = false
			check.Detail = fmt.Sprintf("%s 风格不支持 reasoning_content（消息 %d）", style, i)
			return check
		}
		if types.NormalizeRole(m.Role) != types.RoleAssistant {
			check.Passed = false
			check.Detail = fmt.Sprintf("reasoning_content 只能出现在 assistant 消息（消息 %d）", i)
			return check
		}
	}

	check.Detail = fmt.Sprintf("符合 %s 风格的字段要求", style)
	return check
}

func totalRunes(msgs []types.Message) int {
	total := 0
	for _, m := range msgs {
		total += utf8.RuneCountInString(m.Content)
	}
	return total
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
