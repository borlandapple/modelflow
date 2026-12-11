// Package types holds Router domain types.
package types

import (
	"strings"
	"time"
)

// Complexity 是任务复杂度等级（P1-6 四级制：trivial/simple/medium/complex）。
// 与 docs/06-router/02 的四级定义对齐（该文档命名为 simple/normal/complex/expert，
// 本项目沿用已有的 simple/medium/complex 三档 camelCase 命名，新增 trivial 作为最低档）。
type Complexity string

const (
	ComplexityTrivial Complexity = "trivial"
	ComplexitySimple  Complexity = "simple"
	ComplexityMedium  Complexity = "medium"
	ComplexityComplex Complexity = "complex"
)

// DefaultTrivialOutputTokens 是 trivial 复杂度默认预期输出 Token。
const DefaultTrivialOutputTokens = 80

// 能力标签约定（model_registry.capabilities 中的字符串）。
const (
	CapSupportsCode       = "supports_code"
	CapSupportsJSONOutput = "supports_json_output"
	CapSupportsTools      = "supports_tools"
	CapSupportsImages     = "supports_images"
	CapSupportsReasoning  = "supports_reasoning"
)

// TaskProfile 是复杂度识别的输入信号与结果（TASK-P07-002 / P1-6 四级制）。
// 五个信号各 +1：长 Prompt、代码请求、多步骤、JSON 输出、工具调用；
// 0 → trivial，1 → simple，2 → medium，3+ → complex。
type TaskProfile struct {
	InputTokens int  `json:"input_tokens"`
	LongPrompt  bool `json:"long_prompt"`
	NeedsCode   bool `json:"needs_code"`
	MultiStep   bool `json:"multi_step"`
	NeedsJSON   bool `json:"needs_json"`
	NeedsTools  bool `json:"needs_tools"`
	NeedsVision bool `json:"needs_vision"` // 仅影响能力过滤，不计入信号数

	SignalCount int        `json:"signal_count"`
	Complexity  Complexity `json:"complexity"`

	// Result 是 8 维评分与置信度的结构化结果（§13.1）。
	// AnalyzeComplexity 已填充该字段；用指针 + omitempty 保持旧 JSON 兼容。
	// Score 与 Confidence 参与路由权重微调（最大 ±15%），详见 algorithm/scoring.go。
	Result *ComplexityResult `json:"result,omitempty"`
}

// LongPromptTokenThreshold 是「长 Prompt」信号的 Token 阈值。
const LongPromptTokenThreshold = 1000

// ComplexityFromSignals 按信号计数映射复杂度等级（P1-6 四级制）。
// 0→trivial，1→simple，2→medium，3+→complex。
func ComplexityFromSignals(n int) Complexity {
	switch {
	case n <= 0:
		return ComplexityTrivial
	case n == 1:
		return ComplexitySimple
	case n == 2:
		return ComplexityMedium
	default:
		return ComplexityComplex
	}
}

// ---------------------------------------------------------------------------
// 8 维复杂度评分与置信度（docs/06-router/02-任务复杂度识别算法.md §7.2/§7.3/§11/§12）
//
// AnalyzeComplexity 按 5 信号法产出 Complexity，并填充 TaskProfile.Result
// （8 维评分 + 置信度）。Score/Confidence 参与路由权重微调（最大 ±15%）：
// 置信度越高越信任评分，越低越回归静态权重；不改写五信号决定的复杂度等级。
// ---------------------------------------------------------------------------

// 8 维权重（§7.2/§7.3，总和 1.0）。顺序与文档公式 S/R/C/I/D/O/H/P 一致。
const (
	DimensionWeightSteps       = 0.20 // S 任务步骤数量
	DimensionWeightReasoning   = 0.20 // R 推理要求
	DimensionWeightConstraints = 0.15 // C 约束复杂度
	DimensionWeightInput       = 0.10 // I 输入复杂度
	DimensionWeightDomain      = 0.10 // D 专业领域要求
	DimensionWeightOutput      = 0.10 // O 输出复杂度
	DimensionWeightContext     = 0.10 // H 上下文依赖
	DimensionWeightPrecision   = 0.05 // P 精确性要求
)

// ComplexityDimensions 是 §7.2 的 8 个评估维度，每项取值 0-100。
// 每项代表"该维度的复杂程度"，不是信号布尔值，也不是最终等级。
type ComplexityDimensions struct {
	Steps       float64 `json:"steps"`       // S 任务步骤数量
	Reasoning   float64 `json:"reasoning"`   // R 推理要求
	Constraints float64 `json:"constraints"` // C 约束复杂度
	Input       float64 `json:"input"`       // I 输入复杂度
	Domain      float64 `json:"domain"`      // D 专业领域要求
	Output      float64 `json:"output"`      // O 输出复杂度
	Context     float64 `json:"context"`     // H 上下文依赖
	Precision   float64 `json:"precision"`   // P 精确性要求
}

// WeightedScore 按 §7.3 公式计算 0-100 的加权分。
// 每维先钳制到 0-100，结果再钳制一次，避免外部评分源越界污染分数。
func (d ComplexityDimensions) WeightedScore() float64 {
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 100 {
			return 100
		}
		return v
	}
	score := clamp(d.Steps)*DimensionWeightSteps +
		clamp(d.Reasoning)*DimensionWeightReasoning +
		clamp(d.Constraints)*DimensionWeightConstraints +
		clamp(d.Input)*DimensionWeightInput +
		clamp(d.Domain)*DimensionWeightDomain +
		clamp(d.Output)*DimensionWeightOutput +
		clamp(d.Context)*DimensionWeightContext +
		clamp(d.Precision)*DimensionWeightPrecision
	return clamp(score)
}

// ConfidenceLevel 是 §11.3 的置信度等级。
type ConfidenceLevel string

const (
	ConfidenceHigh    ConfidenceLevel = "high"     // 0.85-1.00 正常使用结果
	ConfidenceMedium  ConfidenceLevel = "medium"   // 0.65-0.84 使用并保留不确定性
	ConfidenceLow     ConfidenceLevel = "low"      // 0.40-0.64 采用保守路由
	ConfidenceVeryLow ConfidenceLevel = "very_low" // 0.00-0.39 使用默认画像
)

// 置信度等级阈值（§11.3）。阈值应可配置，此处仅提供文档基线值。
const (
	ConfidenceHighThreshold   = 0.85
	ConfidenceMediumThreshold = 0.65
	ConfidenceLowThreshold    = 0.40
)

// LevelForConfidence 把 0-1 的置信度映射到等级；越界值按两端钳制。
func LevelForConfidence(c float64) ConfidenceLevel {
	switch {
	case c >= ConfidenceHighThreshold:
		return ConfidenceHigh
	case c >= ConfidenceMediumThreshold:
		return ConfidenceMedium
	case c >= ConfidenceLowThreshold:
		return ConfidenceLow
	default:
		return ConfidenceVeryLow
	}
}

// 证据来源初始可信权重（§11.1）。工程初始参数，需由标注数据校准。
const (
	EvidenceInternalAPI         = 1.00 // 可信内部 API 元数据
	EvidenceRequestStructure    = 0.98 // 实际请求结构
	EvidenceExplicitInstruction = 0.90 // 明确任务指令
	EvidenceStrongRule          = 0.85 // 强规则匹配
	EvidenceMultipleRules       = 0.80 // 多规则一致匹配
	EvidenceContextInference    = 0.60 // 上下文辅助推断
	EvidenceWeakKeyword         = 0.30 // 弱关键词匹配
)

// ConfidenceEvidence 是 §11.2 置信度公式的三个因子。
// 三者分别描述"证据有多强""证据之间是否一致""上下文是否完整"，
// 与分类置信度、复杂度置信度分别计算（§12）。
type ConfidenceEvidence struct {
	Strength     float64 `json:"strength"`     // EvidenceStrength
	Consistency  float64 `json:"consistency"`  // EvidenceConsistency
	Completeness float64 `json:"completeness"` // ContextCompleteness
}

// Value 计算 Confidence = Strength × Consistency × Completeness，钳制到 0-1。
func (e ConfidenceEvidence) Value() float64 {
	clamp01 := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	return clamp01(e.Strength) * clamp01(e.Consistency) * clamp01(e.Completeness)
}

// ComplexityAdjustment 是 §12 里 BaseScore → FinalScore 的一条调整记录。
// 保留 code/source/confidence 以支持审计与后续校准。
type ComplexityAdjustment struct {
	Code       string  `json:"code"`
	Reason     string  `json:"reason"`
	Delta      float64 `json:"delta"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

// ComplexityResult 是 §12/§13.1 的复杂度分析结果。
// Score 为 8 维加权参考分（0-100），Level 为沿用四级制的等级；
// Score/Confidence 参与路由权重微调（最大 ±15%），详见 algorithm/scoring.go。
type ComplexityResult struct {
	Score      float64    `json:"score"`
	Level      Complexity `json:"level"`
	Confidence float64    `json:"confidence"`

	BaseScore  float64 `json:"base_score"`
	FinalScore float64 `json:"final_score"`

	Dimensions      ComplexityDimensions   `json:"dimensions"`
	ConfidenceLevel ConfidenceLevel        `json:"confidence_level"`
	Adjustments     []ComplexityAdjustment `json:"adjustments,omitempty"`
}

// ModelCandidate 是参与路由的候选模型（来自 model_registry）。
type ModelCandidate struct {
	ModelID       string   `json:"model_id"`
	ProviderID    string   `json:"provider_id"`
	ExternalModel string   `json:"external_model"`
	DisplayName   string   `json:"display_name"`
	ContextWindow int      `json:"context_window"`
	Capabilities  []string `json:"capabilities"`
	HealthStatus  string   `json:"health_status"`
	// IsCloud 标识候选来自云端 Provider（P1-4 隐私硬约束）。
	// 由装配层按 provider_type 推导：ollama 为本地，其余（openai/deepseek/openai_compatible）为云端。
	IsCloud bool `json:"is_cloud"`
}

// capabilityAliases 把历史种子里使用的短标签映射到 RequiredCapabilities 要求的
// supports_* 规范标签。两套命名曾并存：seed 用 code/json_output/tool_call/vision，
// 分析器却要求 supports_code/supports_json_output/supports_tools/supports_images，
// 导致带标签的健康模型被能力硬过滤误杀（no_candidate_model 400）。
// 归一化只影响匹配，不改写库里存的标签。
var capabilityAliases = map[string]string{
	"code":        CapSupportsCode,
	"json_output": CapSupportsJSONOutput,
	"tool_call":   CapSupportsTools,
	"tools":       CapSupportsTools,
	"vision":      CapSupportsImages,
	"image_input": CapSupportsImages,
	"reasoning":   CapSupportsReasoning,
	"thinking":    CapSupportsReasoning,
}

// normalizeCapability 返回能力的规范名（已是 supports_* 则原样返回）。
func normalizeCapability(cap string) string {
	if alias, ok := capabilityAliases[strings.ToLower(cap)]; ok {
		return alias
	}
	return cap
}

// HasCapability 报告候选是否声明了某能力标签（兼容短标签别名）。
func (m *ModelCandidate) HasCapability(cap string) bool {
	want := normalizeCapability(cap)
	for _, c := range m.Capabilities {
		if normalizeCapability(c) == want {
			return true
		}
	}
	return false
}

// CapabilitiesKnown 报告候选是否声明了任何能力标签（空列表视为未知，不做硬过滤）。
func (m *ModelCandidate) CapabilitiesKnown() bool {
	return len(m.Capabilities) > 0
}

// ScoreBreakdown 是单候选的四维评分（各维归一化 0-100）。
type ScoreBreakdown struct {
	Quality     float64 `json:"quality"`
	Cost        float64 `json:"cost"`
	Latency     float64 `json:"latency"`
	Reliability float64 `json:"reliability"`
	Total       float64 `json:"total"`
}

// CandidateLog 是决策日志中的单候选记录（含被过滤的候选）。
type CandidateLog struct {
	ModelID            string          `json:"model_id"`
	ProviderID         string          `json:"provider_id"`
	ExternalModel      string          `json:"external_model"`
	ModelName          string          `json:"model_name"`
	ExcludedReason     string          `json:"excluded_reason,omitempty"`
	Scores             *ScoreBreakdown `json:"scores,omitempty"`
	EstimatedCost      float64         `json:"estimated_cost"`
	EstimatedLatencyMs int64           `json:"estimated_latency_ms"`
}

// TaskSignals 是复杂度判定的布尔信号明细（M1：从 decision_reason 文本中结构化出来）。
type TaskSignals struct {
	InputTokens int  `json:"input_tokens"`
	LongPrompt  bool `json:"long_prompt"`
	NeedsCode   bool `json:"needs_code"`
	MultiStep   bool `json:"multi_step"`
	NeedsJSON   bool `json:"needs_json"`
	NeedsTools  bool `json:"needs_tools"`
	NeedsVision bool `json:"needs_vision"`
}

// DecisionLog 是一次路由决策的完整记录（router_decisions 行）。
type DecisionLog struct {
	ID              string         `json:"id"`
	RequestRecordID string         `json:"request_record_id,omitempty"`
	TenantID        string         `json:"tenant_id,omitempty"`
	TraceID         string         `json:"trace_id,omitempty"`
	StrategyID      string         `json:"strategy_id,omitempty"`
	PromptSummary   string         `json:"prompt_summary,omitempty"`
	Complexity      Complexity     `json:"complexity"`
	SelectedModelID string         `json:"selected_model_id"`
	FinalScore      float64        `json:"final_score"`
	EstimatedCost   float64        `json:"estimated_cost"`
	DecisionReason  string         `json:"decision_reason"`
	Candidates      []CandidateLog `json:"candidates"`
	DurationMs      int64          `json:"duration_ms"`
	DecidedAt       time.Time      `json:"decided_at"`

	// M1 误判可观测：复杂度信号与置信度的结构化字段。
	TaskScore       float64      `json:"task_score,omitempty"`
	TaskConfidence  float64      `json:"task_confidence,omitempty"`
	ConfidenceLevel string       `json:"confidence_level,omitempty"`
	SignalCount     int          `json:"signal_count,omitempty"`
	Signals         *TaskSignals `json:"signals,omitempty"`

	// M2 在线学习：探索标记与调权分数（未启用时为空）。
	BanditMode  string  `json:"bandit_mode,omitempty"`
	BanditScore float64 `json:"bandit_score,omitempty"`
}

// DecisionFeedback 是一次人工纠正信号（route_decision_feedback 行）。
type DecisionFeedback struct {
	ID               string    `json:"id"`
	DecisionID       string    `json:"decision_id"`
	TenantID         string    `json:"tenant_id,omitempty"`
	CorrectionType   string    `json:"correction_type"`
	OriginalModelID  string    `json:"original_model_id,omitempty"`
	CorrectedModelID string    `json:"corrected_model_id,omitempty"`
	Complexity       string    `json:"complexity,omitempty"`
	Source           string    `json:"source"`
	Note             string    `json:"note,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

// CorrectionRateRow 是按复杂度分桶的纠正率聚合结果。
type CorrectionRateRow struct {
	Complexity  string  `json:"complexity"`
	Decisions   int64   `json:"decisions"`
	Corrections int64   `json:"corrections"`
	Rate        float64 `json:"rate"`
}

// StrategyWeights 是四维评分权重，和必须为 1。
type StrategyWeights struct {
	Quality     float64 `json:"quality"`
	Cost        float64 `json:"cost"`
	Latency     float64 `json:"latency"`
	Reliability float64 `json:"reliability"`
}

// DefaultWeights 是 README TASK-P07-007 规定的默认权重。
func DefaultWeights() StrategyWeights {
	return StrategyWeights{Quality: 0.4, Cost: 0.3, Latency: 0.2, Reliability: 0.1}
}

// Strategy 是路由策略（routing_strategies 行）。
type Strategy struct {
	ID                   string             `json:"id"`
	Name                 string             `json:"name"`
	Enabled              bool               `json:"enabled"`
	Weights              StrategyWeights    `json:"weights"`
	ExpectedOutputTokens map[string]int     `json:"expected_output_tokens"`
	QualityScores        map[string]float64 `json:"quality_scores"`
	LatencyColdStartMs   int64              `json:"latency_cold_start_ms"`
	MaxCandidates        int                `json:"max_candidates"`
	UpdatedAt            time.Time          `json:"updated_at"`
	// Version/Status 为 P1-5 版本化元数据；Snapshot 字段由版本快照反序列化填入。
	Version     int        `json:"version,omitempty"`
	Status      string     `json:"status,omitempty"` // draft | published | archived
	CreatedAt   time.Time  `json:"created_at,omitempty"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}

// DefaultQualityScore 是模型无历史质量数据时的保守默认分。
const DefaultQualityScore = 60.0

// DefaultStrategy 返回与迁移 seed 一致的内建默认策略（DB 不可用时兜底）。
func DefaultStrategy() *Strategy {
	return &Strategy{
		Name:    "default",
		Enabled: true,
		Weights: DefaultWeights(),
		ExpectedOutputTokens: map[string]int{
			string(ComplexityTrivial): DefaultTrivialOutputTokens,
			string(ComplexitySimple):  200,
			string(ComplexityMedium):  500,
			string(ComplexityComplex): 1500,
		},
		QualityScores:      map[string]float64{},
		LatencyColdStartMs: 2000,
		MaxCandidates:      3,
	}
}

// ExpectedOutput 返回该复杂度等级的预期输出 Token 数（TASK-P07-004 / P1-6）。
func (s *Strategy) ExpectedOutput(c Complexity) int {
	if n, ok := s.ExpectedOutputTokens[string(c)]; ok && n > 0 {
		return n
	}
	switch c {
	case ComplexityTrivial:
		return DefaultTrivialOutputTokens
	case ComplexitySimple:
		return 200
	case ComplexityComplex:
		return 1500
	default:
		return 500
	}
}
