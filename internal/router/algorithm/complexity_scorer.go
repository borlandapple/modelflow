// Package algorithm 的复杂度评分器：按 docs/06-router/02 §7.2/§7.3/§11/§12
// 填充 8 维分数与置信度。本期用规则计算（无网络调用，符合文档"默认 0 次额外模型调用"）；
// 后续接入本地模型判定时只需替换本文件的评分来源，下游接口不变。
package algorithm

import (
	"strings"

	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

var (
	reasoningSignals = []string{
		"推理", "证明", "推导", "分析", "比较", "为什么", "解释原因",
		"reasoning", "prove", "derive", "analyze", "compare", "why",
	}
	constraintSignals = []string{
		"必须", "不得", "只能", "不能", "要求", "限制", "前提", "条件是",
		"must", "cannot", "only", "constraint", "require", "provided that",
	}
	domainSignals = []string{
		"法律", "医疗", "临床", "金融", "会计", "税法", "数学", "物理", "架构",
		"legal", "medical", "clinical", "financial", "tax", "mathematical", "architecture",
	}
	precisionSignals = []string{
		"精确", "严格", "完全一致", "逐字", "不得有误", "高精度",
		"exact", "precise", "verbatim", "strictly", "no error",
	}
	contextSignals = []string{
		"上面", "前文", "继续", "刚才", "按之前", "如上",
		"above", "previous", "continue", "as before",
	}
	deliverableSignals = []string{
		"报告", "表格", "多个文件", "分别输出", "两部分",
		"report", "table", "separately", "two parts",
	}
	conditionSignals = []string{"如果", "否则", "若", "当", "if ", "else", "when "}
)

// ScoreComplexity 计算 8 维评分与置信度，填充 ComplexityResult。
// level 沿用 AnalyzeComplexity 的五信号等级，保证 Score 与现有等级口径并存；
// Score 是独立参考分（0-100），本期只影响路由评分权重，不改变等级与预期输出。
func ScoreComplexity(level rtypes.Complexity, inputTokens int, msgs []Message, tools int) rtypes.ComplexityResult {
	var sb strings.Builder
	for _, m := range msgs {
		sb.WriteString(m.Content)
		sb.WriteByte('\n')
	}
	text := sb.String()
	lower := strings.ToLower(text)

	var adjustments []rtypes.ComplexityAdjustment
	add := func(code, reason string, delta, confidence float64) {
		adjustments = append(adjustments, rtypes.ComplexityAdjustment{
			Code: code, Reason: reason, Delta: delta,
			Source: "rule", Confidence: confidence,
		})
	}

	d := rtypes.ComplexityDimensions{
		Steps:       scoreSteps(text, lower, add),
		Reasoning:   scoreReasoning(lower, add),
		Constraints: scoreConstraints(lower, add),
		Input:       scoreInput(inputTokens, lower, add),
		Domain:      scoreDomain(lower, add),
		Output:      scoreOutput(lower, add),
		Context:     scoreContext(msgs, lower, add),
		Precision:   scorePrecision(lower, add),
	}

	evidence := buildConfidenceEvidence(inputTokens, msgs, tools, text, lower, d)
	confidence := evidence.Value()
	score := d.WeightedScore()

	return rtypes.ComplexityResult{
		Score:           score,
		Level:           level,
		Confidence:      confidence,
		BaseScore:       score,
		FinalScore:      score,
		Dimensions:      d,
		ConfidenceLevel: rtypes.LevelForConfidence(confidence),
		Adjustments:     adjustments,
	}
}

// scoreSteps 按 §7.4 的分数参考表评分：单一操作 10、两简单操作 25、
// 三依赖步骤 50、有条件判断 70、多阶段规划 90。
func scoreSteps(text, lower string, add func(string, string, float64, float64)) float64 {
	score := 10.0
	enumCount := len(enumLineRe.FindAllString(text, -1))
	hasStep := containsAny(lower, stepSignals)
	hasCondition := containsAny(lower, conditionSignals)
	switch {
	case enumCount >= 5 && hasCondition:
		score = 90
	case enumCount >= 3:
		score = 70
	case enumCount >= 2:
		score = 50
	case hasStep:
		score = 25
	}
	if score > 10 {
		add("steps", "enum_lines_or_step_words", score-10, rtypes.EvidenceStrongRule)
	}
	return score
}

func scoreReasoning(lower string, add func(string, string, float64, float64)) float64 {
	score := 10.0
	hits := countHits(lower, reasoningSignals)
	switch {
	case hits >= 2:
		score = 80
	case hits == 1:
		score = 70
	}
	if score > 10 {
		add("reasoning", "reasoning_keywords", score-10, rtypes.EvidenceWeakKeyword)
	}
	return score
}

func scoreConstraints(lower string, add func(string, string, float64, float64)) float64 {
	score := 5.0
	hits := countHits(lower, constraintSignals)
	switch {
	case hits >= 5:
		score = 80
	case hits >= 3:
		score = 60
	case hits >= 1:
		score = 30
	}
	if containsAny(lower, jsonSignals) {
		score += 10
	}
	if score > 5 {
		add("constraints", "explicit_constraints", score-5, rtypes.EvidenceStrongRule)
	}
	return score
}

func scoreInput(inputTokens int, lower string, add func(string, string, float64, float64)) float64 {
	score := 10.0
	if inputTokens >= rtypes.LongPromptTokenThreshold {
		score = 60
		if inputTokens >= 4000 {
			score = 80
		}
		add("input", "long_prompt", score-10, rtypes.EvidenceWeakKeyword)
	}
	if containsAny(lower, codeSignals) {
		if score < 50 {
			score = 50
		}
		add("input", "code_content", 40, rtypes.EvidenceStrongRule)
	}
	if strings.Contains(lower, "image_url") {
		if score < 55 {
			score = 55
		}
		add("input", "multimodal", 45, rtypes.EvidenceRequestStructure)
	}
	return score
}

func scoreDomain(lower string, add func(string, string, float64, float64)) float64 {
	hits := countHits(lower, domainSignals)
	score := 10.0
	switch {
	case hits >= 2:
		score = 75
	case hits == 1:
		score = 60
	}
	if score > 10 {
		add("domain", "domain_keywords", score-10, rtypes.EvidenceWeakKeyword)
	}
	return score
}

func scoreOutput(lower string, add func(string, string, float64, float64)) float64 {
	score := 10.0
	if containsAny(lower, jsonSignals) {
		score = 50
		add("output", "structured_output", 40, rtypes.EvidenceRequestStructure)
	}
	if countHits(lower, deliverableSignals) >= 2 {
		score = 70
		add("output", "multiple_deliverables", 60, rtypes.EvidenceStrongRule)
	}
	return score
}

func scoreContext(msgs []Message, lower string, add func(string, string, float64, float64)) float64 {
	score := 10.0
	if len(msgs) >= 4 {
		score = 40
		add("context", "multi_turn", 30, rtypes.EvidenceRequestStructure)
	}
	if containsAny(lower, contextSignals) {
		if score < 60 {
			score = 60
		}
		add("context", "anaphora", 50, rtypes.EvidenceContextInference)
	}
	return score
}

func scorePrecision(lower string, add func(string, string, float64, float64)) float64 {
	hits := countHits(lower, precisionSignals)
	score := 10.0
	switch {
	case hits >= 2:
		score = 85
	case hits == 1:
		score = 70
	}
	if score > 10 {
		add("precision", "precision_keywords", score-10, rtypes.EvidenceWeakKeyword)
	}
	return score
}

// buildConfidenceEvidence 按 §11.1 的来源权重与 §11.2 三因子构造置信度证据。
func buildConfidenceEvidence(inputTokens int, msgs []Message, tools int, text, lower string,
	d rtypes.ComplexityDimensions) rtypes.ConfidenceEvidence {
	// Strength：取本次命中证据中可信度最高的来源。
	strength := rtypes.EvidenceWeakKeyword
	switch {
	case tools > 0 || strings.Contains(lower, "image_url") || containsAny(lower, jsonSignals):
		strength = rtypes.EvidenceRequestStructure
	case enumLineRe.MatchString(text) || containsAny(lower, codeSignals) || containsAny(lower, constraintSignals):
		strength = rtypes.EvidenceStrongRule
	}

	// Consistency：被抬高的维度越多，规则之间越一致。
	raised := 0
	for _, v := range []float64{d.Steps, d.Reasoning, d.Constraints, d.Input,
		d.Domain, d.Output, d.Context, d.Precision} {
		if v >= 30 {
			raised++
		}
	}
	var consistency float64
	switch {
	case raised == 0:
		consistency = 0.4
	case raised == 1:
		consistency = 0.6
	case raised == 2:
		consistency = 0.8
	default:
		consistency = 0.9
	}

	// Completeness：单轮纯文本也有基础完整度；system/多轮/工具仅小幅加分。
	completeness := 0.75
	hasUser, hasSystem := false, false
	for _, m := range msgs {
		switch strings.ToLower(m.Role) {
		case "user":
			hasUser = true
		case "system":
			hasSystem = true
		}
	}
	if hasUser {
		completeness += 0.05
	}
	if hasSystem {
		completeness += 0.10
	}
	if len(msgs) >= 3 {
		completeness += 0.05
	}
	if tools > 0 {
		completeness += 0.05
	}
	if inputTokens <= 0 {
		completeness -= 0.15
	}

	return rtypes.ConfidenceEvidence{
		Strength:     strength,
		Consistency:  consistency,
		Completeness: completeness,
	}
}

// countHits 统计命中了几类信号（同一信号重复出现只计一次）。
func countHits(lower string, needles []string) int {
	n := 0
	for _, needle := range needles {
		if strings.Contains(lower, needle) {
			n++
		}
	}
	return n
}
