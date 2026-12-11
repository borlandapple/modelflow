package evaluator

import (
	"github.com/modelflow/modelflow/internal/quality/validator"
)

// SemanticResult 是规则级语义评估输出（关键词/章节 hint 近似任务完成度）。
// LLM Judge 已由 P1-3 实现，可在 Feature.JudgeEnabled 开启时提供语义级评分；
// 本规则级评估始终作为兜底，独立于 Judge 是否启用。
type SemanticResult struct {
	Checks []validator.Check // nil 表示无 hint，该段不参与评分
}

// EvaluateSemantic 用请求携带的规则 hint 做语义评估（关键词、章节）。
func EvaluateSemantic(output string, requiredKeywords, requiredSections []string) SemanticResult {
	return SemanticResult{Checks: validator.ValidateRules(output, requiredKeywords, requiredSections)}
}
