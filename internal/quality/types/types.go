// Package types holds Quality Engine domain types.
package types

import "strings"

// FailureCategory 是质量失败分类（TASK-P08-005，README 六类）。
type FailureCategory string

const (
	CategoryNone           FailureCategory = ""
	CategoryStructureError FailureCategory = "STRUCTURE_ERROR"
	CategoryRuleViolation  FailureCategory = "RULE_VIOLATION"
	CategoryCodeTestFailed FailureCategory = "CODE_TEST_FAILED"
	CategorySemanticPoor   FailureCategory = "SEMANTIC_POOR"
	CategoryPartialOK      FailureCategory = "PARTIAL_OK"
	CategoryUnknown        FailureCategory = "UNKNOWN"
)

// CategoryUpgradable 报告该分类是否触发模型升级（TASK-P08-005 表格）。
func CategoryUpgradable(c FailureCategory) bool {
	switch c {
	case CategoryStructureError, CategoryRuleViolation, CategoryCodeTestFailed, CategorySemanticPoor:
		return true
	default:
		return false // PARTIAL_OK / UNKNOWN 默认不升级
	}
}

// UpgradeDecision 是三态升级决策（TASK-P08-006）。
type UpgradeDecision string

const (
	DecisionContinue       UpgradeDecision = "CONTINUE"
	DecisionUpgradeNeeded  UpgradeDecision = "UPGRADE_NEEDED"
	DecisionAcceptWithWarn UpgradeDecision = "ACCEPT_WITH_WARNING"
)

// ColumnValue 映射到 quality_results.upgrade_decision CHECK 枚举。
func (d UpgradeDecision) ColumnValue() string {
	switch d {
	case DecisionUpgradeNeeded:
		return "triggered"
	case DecisionAcceptWithWarn:
		return "accepted_with_warning"
	default:
		return "none"
	}
}

// DecisionFromColumn 是 ColumnValue 的逆映射。
func DecisionFromColumn(v string) UpgradeDecision {
	switch v {
	case "triggered":
		return DecisionUpgradeNeeded
	case "accepted_with_warning":
		return DecisionAcceptWithWarn
	default:
		return DecisionContinue
	}
}

// 评估段名。
const (
	SectionStructure = "structure"
	SectionSemantic  = "semantic"
	SectionCode      = "code"
)

// 段权重（按适用段归一化，TASK-P08-001 第 5 步）。
const (
	WeightStructure = 50.0
	WeightSemantic  = 30.0
	WeightCode      = 20.0
)

// DefaultPassThreshold 是质量通过阈值（设计文档 doc01 默认 75）。
const DefaultPassThreshold = 75.0

// MinSamplesForRouting 是质量历史参与路由评分的最小样本数（TASK-P08-007 保守默认）。
const MinSamplesForRouting = 5

// CheckDetail 是单项检查的明细（quality_results.details 元素）。
type CheckDetail struct {
	Section string `json:"section"`
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Skipped bool   `json:"skipped,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// ---- P1-3：六维评分、任务类型权重与 7 态建议动作 ----

// Dimension 是质量评分维度（docs/07-quality/01 §8.1 的六个默认维度）。
type Dimension string

const (
	DimStructure    Dimension = "structure_correctness"
	DimConstraint   Dimension = "constraint_compliance"
	DimCompleteness Dimension = "task_completeness"
	DimSemantic     Dimension = "semantic_correctness"
	DimFactual      Dimension = "factual_reliability"
	DimResponse     Dimension = "response_quality"
)

// AllDimensions 是稳定的维度顺序（序列化与管理端展示顺序）。
var AllDimensions = []Dimension{
	DimStructure, DimConstraint, DimCompleteness, DimSemantic, DimFactual, DimResponse,
}

// DimensionScore 是单维度得分与权重，skipped=true 表示该维度本次无信号不参与归一化。
type DimensionScore struct {
	Name    string  `json:"name"`
	Score   float64 `json:"score"`
	Weight  float64 `json:"weight"`
	Checks  int     `json:"checks"`
	Skipped bool    `json:"skipped,omitempty"`
}

// 任务类型（metadata.modelflow_quality.task_type）。
const (
	TaskTypeGeneral       = "general"
	TaskTypeCode          = "code_generation"
	TaskTypeJSON          = "json_output"
	TaskTypeQA            = "qa"
	TaskTypeSummarization = "summarization"
)

// DefaultDimensionWeights 返回任务类型的初始维度权重（和为 1，docs/07-quality/01 §8.1）。
// 未知任务类型回退到通用权重。代码生成提高可执行验证（factual）权重、降低表达质量权重。
func DefaultDimensionWeights(taskType string) map[string]float64 {
	switch taskType {
	case TaskTypeCode:
		return map[string]float64{
			string(DimStructure): 0.10, string(DimConstraint): 0.15, string(DimCompleteness): 0.20,
			string(DimSemantic): 0.15, string(DimFactual): 0.35, string(DimResponse): 0.05,
		}
	case TaskTypeJSON:
		return map[string]float64{
			string(DimStructure): 0.35, string(DimConstraint): 0.25, string(DimCompleteness): 0.15,
			string(DimSemantic): 0.15, string(DimFactual): 0.05, string(DimResponse): 0.05,
		}
	case TaskTypeQA:
		return map[string]float64{
			string(DimStructure): 0.10, string(DimConstraint): 0.15, string(DimCompleteness): 0.20,
			string(DimSemantic): 0.35, string(DimFactual): 0.15, string(DimResponse): 0.05,
		}
	case TaskTypeSummarization:
		return map[string]float64{
			string(DimStructure): 0.10, string(DimConstraint): 0.20, string(DimCompleteness): 0.30,
			string(DimSemantic): 0.25, string(DimFactual): 0.10, string(DimResponse): 0.05,
		}
	default:
		return map[string]float64{
			string(DimStructure): 0.15, string(DimConstraint): 0.25, string(DimCompleteness): 0.25,
			string(DimSemantic): 0.20, string(DimFactual): 0.10, string(DimResponse): 0.05,
		}
	}
}

// NormalizeDimensionWeights 校验并归一化画像权重：丢弃未知维度与非正权重，
// 仅保留正数且总和 > 0 的权重；无效输入返回 ok=false，调用方应回退到任务类型默认权重。
func NormalizeDimensionWeights(in map[string]float64) (map[string]float64, bool) {
	allowed := make(map[string]bool, len(AllDimensions))
	for _, d := range AllDimensions {
		allowed[string(d)] = true
	}
	out := make(map[string]float64, len(AllDimensions))
	sum := 0.0
	for name, w := range in {
		if !allowed[name] || w <= 0 {
			continue
		}
		out[name] = w
		sum += w
	}
	if sum <= 0 {
		return nil, false
	}
	for name := range out {
		out[name] = out[name] / sum
	}
	return out, true
}

// DimensionForCheck 将一次检查归属到六维之一。
// 代码可执行验证归入 factual_reliability（可观测事实证据），Judge 归入 semantic_correctness。
func DimensionForCheck(section, name string) Dimension {
	if section == SectionStructure {
		return DimStructure
	}
	if section == SectionCode || strings.HasPrefix(name, "compile:") {
		return DimFactual
	}
	if name == "judge.overall" {
		return DimSemantic
	}
	if strings.Contains(name, "section") {
		return DimCompleteness
	}
	return DimConstraint
}

// SuggestedAction 是 Quality 对应用层的 7 态建议（docs/07-quality/04 §4.3）。
// Quality 永不执行该动作；Application 必须重新校验预算、权限、副作用与重试上限。
type SuggestedAction string

const (
	ActionAccept       SuggestedAction = "accept"
	ActionRetrySame    SuggestedAction = "retry_same_model"
	ActionUpgrade      SuggestedAction = "upgrade_model"
	ActionChangePrompt SuggestedAction = "change_prompt_strategy"
	ActionHumanReview  SuggestedAction = "human_review"
	ActionReject       SuggestedAction = "reject"
	ActionStop         SuggestedAction = "stop"
)

// ColumnValue 写入 quality_results.suggested_action（CHECK 枚举）。
func (a SuggestedAction) ColumnValue() string {
	if a == "" {
		return string(ActionAccept)
	}
	return string(a)
}

// ActionFromColumn 从数据库值恢复建议动作；未知/空值回退 accept。
func ActionFromColumn(v string) SuggestedAction {
	switch SuggestedAction(v) {
	case ActionAccept, ActionRetrySame, ActionUpgrade, ActionChangePrompt,
		ActionHumanReview, ActionReject, ActionStop:
		return SuggestedAction(v)
	default:
		return ActionAccept
	}
}

// SuggestionInput 是 SuggestAction 的纯函数入参（不依赖 Quality 接口包）。
type SuggestionInput struct {
	Passed      bool
	Category    FailureCategory
	Score       float64
	JudgeResult string // pass | fail | inconclusive | unavailable | invalid_response | ""
}

// SuggestAction 由评估结论导出对外建议；不改变 UpgradeDecision 三态执行语义。
func SuggestAction(in SuggestionInput) SuggestedAction {
	if in.Category == CategoryStructureError {
		return ActionChangePrompt
	}
	if in.Category == CategoryCodeTestFailed {
		return ActionUpgrade
	}
	switch in.JudgeResult {
	case "inconclusive", "unavailable", "invalid_response":
		return ActionHumanReview
	case "fail":
		return ActionUpgrade
	}
	switch in.Category {
	case CategorySemanticPoor:
		return ActionUpgrade
	case CategoryRuleViolation:
		if in.Score < 40 {
			return ActionReject
		}
		return ActionRetrySame
	case CategoryPartialOK:
		return ActionRetrySame
	case CategoryNone:
		return ActionAccept
	default:
		return ActionHumanReview
	}
}
