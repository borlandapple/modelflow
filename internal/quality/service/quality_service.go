// Package service 实现质量评估主编排（README TASK-P08-001 五步流程）。
package service

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/observability/tracing"
	"github.com/modelflow/modelflow/internal/quality/evaluator"
	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	"github.com/modelflow/modelflow/internal/quality/repository"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
	"github.com/modelflow/modelflow/internal/quality/validator"
)

// QualityService 顺序执行：结构验证 → 规则级语义 → 代码编译检查 → 评分 → 分类与决策。
// 内部异常一律降级（UNKNOWN / 段跳过），绝不打断用户请求。
// ProfileLookup 由 repository.ProfileRepo 实现；nil = 画像覆盖关闭（单测/未迁移部署）。
type ProfileLookup interface {
	Get(ctx context.Context, tenantID, modelID, taskType, complexity string) (*repository.Profile, error)
}

type QualityService struct {
	results   *repository.QualityResultRepo // nil = 不落库（单测）
	threshold float64
	judge     qiface.Judge // nil = LLM Judge 关闭（默认）

	profiles     ProfileLookup                // P1-3：画像权重覆盖
	profileEvent qiface.ProfileRefreshEmitter // P1-3：异步画像刷新事件
	sandbox      qiface.SandboxSubmitter      // P1-2：不可信代码异步沙箱执行
	tracer       *tracing.Tracer              // OTel 追踪器（nil = 关闭，nil-safe）
}

// SetTracer 注入 OTLP 追踪器（nil = 关闭）；对 nil receiver/nil tracer 均安全。
func (s *QualityService) SetTracer(t *tracing.Tracer) { s.tracer = t }

// startSpan 借助 *Tracer 的 nil-safe Start；tracer 为 nil 时返回 noop span。
func (s *QualityService) startSpan(ctx context.Context, name string, attrs ...tracing.Attr) (context.Context, tracing.Span) {
	return s.tracer.Start(ctx, name, attrs...)
}

// UseSandbox 注入沙箱提交端口；未注入时只做编译检查（默认）。
func (s *QualityService) UseSandbox(sub qiface.SandboxSubmitter) { s.sandbox = sub }

// UseProfiles 注入画像读取端口；未注入时只用静态任务类型权重。
func (s *QualityService) UseProfiles(p ProfileLookup) { s.profiles = p }

// UseProfileRefreshEmitter 注入 Outbox 事件端口；未注入时只落质量结果不触发刷新。
func (s *QualityService) UseProfileRefreshEmitter(e qiface.ProfileRefreshEmitter) { s.profileEvent = e }

func NewQualityService(results *repository.QualityResultRepo, threshold float64, judges ...qiface.Judge) *QualityService {
	if threshold <= 0 {
		threshold = qtypes.DefaultPassThreshold
	}
	var judge qiface.Judge
	if len(judges) > 0 {
		judge = judges[0]
	}
	return &QualityService{results: results, threshold: threshold, judge: judge}
}

// Evaluate 执行完整评估流程；req 中的 RequestRecordID/CallRecordID 存在时结果 best-effort 落库。
func (s *QualityService) Evaluate(ctx context.Context, req qiface.QualityRequest) (*qiface.QualityResult, error) {
	started := time.Now()
	// OTel：Quality 模块内部子 span，挂在 App 层 quality.evaluate 之下。
	// nil tracer 时为 noop，零开销。
	ctx, span := s.startSpan(ctx, "quality.engine",
		tracing.Attr{Key: "request.id", Value: req.RequestID},
		tracing.Attr{Key: "model.id", Value: req.ModelID},
	)
	defer span.End()

	details := make([]qtypes.CheckDetail, 0, 8)
	addChecks := func(section string, checks []validator.Check) {
		for _, c := range checks {
			details = append(details, qtypes.CheckDetail{
				Section: section, Name: c.Name, Passed: c.Passed, Skipped: c.Skipped, Detail: c.Detail,
			})
		}
	}

	// 1. 结构验证
	format := effectiveFormat(req)
	formatChecks, parsed := validator.ValidateFormat(req.ModelOutput, format)
	addChecks(qtypes.SectionStructure, formatChecks)

	empty := hasFailed(formatChecks, "empty_output")
	unparsable := hasFailed(formatChecks, "json_parse")
	unclosed := hasFailed(formatChecks, "fence_closure")

	if !empty && !unparsable && parsed != nil && req.JSONSchema != nil {
		serrs := validator.ValidateSchema(parsed, req.JSONSchema)
		if len(serrs) == 0 {
			details = append(details, qtypes.CheckDetail{
				Section: qtypes.SectionStructure, Name: "json_schema", Passed: true})
		} else {
			msgs := make([]string, 0, len(serrs))
			for i, e := range serrs {
				if i >= 10 {
					msgs = append(msgs, fmt.Sprintf("... (%d more)", len(serrs)-i))
					break
				}
				msgs = append(msgs, e.Error())
			}
			details = append(details, qtypes.CheckDetail{
				Section: qtypes.SectionStructure, Name: "json_schema", Passed: false,
				Detail: strings.Join(msgs, "; "),
			})
		}
	}
	schemaFailed := hasFailedDetails(details, "json_schema")

	if empty {
		zero := 0.0
		res := &qiface.QualityResult{
			Score: 0, Passed: false, FailureCategory: qtypes.CategoryStructureError,
			Details: detailMessages(details), Checks: details, DurationMs: ms(started),
			RuleScore: &zero, JudgeResult: "skipped_structure_error",
		}
		s.applyScoreProfile(ctx, req, res)
		return s.finish(ctx, req, res)
	}

	// 2. 规则级语义检查
	sem := evaluator.EvaluateSemantic(req.ModelOutput, req.RequiredKeywords, req.RequiredSections)
	addChecks(qtypes.SectionSemantic, sem.Checks)
	ruleFailed := anyFailed(sem.Checks)

	// 3. 代码输出测试（条件触发）
	var codeChecks []validator.Check
	codeReq := pickCode(req)
	if codeReq != nil {
		r := evaluator.CheckCode(ctx, codeReq.lang, codeReq.code)
		if r.Skipped {
			codeChecks = append(codeChecks, validator.Check{Name: "compile:" + r.Language, Skipped: true, Detail: r.Detail})
		} else {
			codeChecks = append(codeChecks, validator.Check{Name: "compile:" + r.Language, Passed: r.Passed, Detail: r.Detail})
		}
		addChecks(qtypes.SectionCode, codeChecks)
	}
	codeFailed := anyFailed(codeChecks)

	// 3.6 P1-2 沙箱：仅显式 code_language 时提交；主链路不等待 Docker，
	// 只追加 skipped 检查，绝不把 queued 当作"测试通过"。
	type sandboxMeta struct {
		jobID, status, detail string
	}
	var sb sandboxMeta
	if codeReq != nil && s.sandbox != nil && !req.DisableSandbox && req.CodeLanguage != "" {
		sub, err := s.sandbox.Submit(ctx, qiface.SandboxRequest{
			TenantID: req.TenantID, RequestID: req.RequestID, CallRecordID: req.CallRecordID,
			ModelID: req.ModelID, Language: codeReq.lang, Source: codeReq.code,
		})
		if err != nil {
			sb.detail = "sandbox submit failed (not verified): " + err.Error()
		} else if sub != nil {
			sb.jobID, sb.status = sub.JobID, sub.Status
			sb.detail = "sandbox job " + sub.JobID + " queued; execution result is asynchronous"
		}
		if sb.detail != "" {
			details = append(details, qtypes.CheckDetail{
				Section: qtypes.SectionCode, Name: "sandbox:queued", Skipped: true, Detail: sb.detail,
			})
		}
	}

	// 4/5. 评分 + 分类
	structureFailed := unparsable || unclosed || schemaFailed
	ruleScore := sectionScore(details)
	res := &qiface.QualityResult{
		Score: ruleScore, Details: detailMessages(details), Checks: details, DurationMs: ms(started),
		SandboxJobID: sb.jobID, SandboxStatus: sb.status,
	}
	res.RuleScore = &ruleScore

	// 3.5 LLM Judge（P1-1）：规则优先——确定性结构/代码检查失败时不额外花钱调用 Judge。
	// Judge 失败或证据不足（inconclusive）时只追加 skipped 检查，评分回退到规则级。
	var judgeFailed bool
	judgeAttempted := s.judge != nil && !req.DisableJudge && !structureFailed && !codeFailed
	if judgeAttempted {
		jm := s.runJudge(ctx, req)
		addChecks(qtypes.SectionSemantic, jm.checks)
		judgeFailed = anyFailed(jm.checks)
		res.JudgeScore = jm.score
		res.JudgeResult = jm.result
		res.JudgeReason = jm.reason
		res.JudgeEvidence = jm.evidence
		res.JudgeModel = jm.model
		res.JudgeTokens = jm.tokens
		res.JudgeCost = jm.cost
		res.JudgeLatencyMs = jm.latencyMs
		res.Score = sectionScore(details) // 含 Judge 检查的最终分
		res.Checks = details              // addChecks 可能触发底层数组扩容，需重新赋值
		res.Details = detailMessages(details)
	}

	// P1-3：画像样本充足时以画像权重重算分数，再进入分类/通过判定。
	s.applyScoreProfile(ctx, req, res)

	switch {
	case structureFailed:
		res.FailureCategory = qtypes.CategoryStructureError
	case codeFailed:
		res.FailureCategory = qtypes.CategoryCodeTestFailed
	case judgeFailed:
		res.FailureCategory = qtypes.CategorySemanticPoor
	case ruleFailed:
		if res.Score >= s.threshold {
			res.FailureCategory = qtypes.CategoryPartialOK
		} else {
			res.FailureCategory = qtypes.CategoryRuleViolation
		}
	case res.Score < s.threshold && applicableSections(details) > 0:
		res.FailureCategory = qtypes.CategorySemanticPoor
	default:
		res.FailureCategory = qtypes.CategoryNone
	}
	res.Passed = !structureFailed && !codeFailed && !judgeFailed && res.Score >= s.threshold

	span.SetAttr("quality.score", strconv.FormatFloat(res.Score, 'f', 2, 64))
	span.SetAttr("quality.passed", strconv.FormatBool(res.Passed))
	span.SetAttr("quality.failure_category", string(res.FailureCategory))
	span.SetAttr("quality.judge_used", strconv.FormatBool(judgeAttempted))

	return s.finish(ctx, req, res)
}

// judgeMeta 是单次 Judge 调用对评分与可观测性的贡献。
type judgeMeta struct {
	checks    []validator.Check
	score     *float64
	result    string
	reason    string
	evidence  string
	model     string
	tokens    int
	cost      float64
	latencyMs int64
}

// runJudge 通过 App 层端口调用 Judge，并把结构化判定转换为 semantic 段检查。
// 任何失败只产生 skipped 检查，绝不返回 error 中断评估。
func (s *QualityService) runJudge(ctx context.Context, req qiface.QualityRequest) *judgeMeta {
	m := &judgeMeta{}
	ctx, span := s.startSpan(ctx, "quality.judge",
		tracing.Attr{Key: "request.id", Value: req.RequestID},
	)
	defer func() {
		span.SetAttr("judge.result", m.result)
		span.SetAttr("judge.model", m.model)
		span.SetAttr("judge.tokens", strconv.Itoa(m.tokens))
		span.End()
	}()
	out, err := s.judge.Evaluate(ctx, qiface.JudgeInput{
		RequestID:    req.RequestID,
		TenantID:     req.TenantID,
		SystemPrompt: evaluator.JudgeSystemPrompt(),
		UserPrompt:   evaluator.BuildJudgeUserPrompt(req),
	})
	if err != nil || out == nil {
		msg := "judge unavailable"
		if err != nil {
			msg += ": " + truncateJudgeText(err.Error(), 200)
		}
		slog.Warn("llm judge failed, falling back to rule-based semantic",
			"request_id", req.RequestID, "error", msg)
		m.result = "unavailable"
		m.checks = []validator.Check{{Name: "judge.overall", Skipped: true, Detail: msg}}
		return m
	}

	m.model, m.tokens = out.Model, out.TotalTokens
	m.cost, m.latencyMs = out.Cost, out.LatencyMs
	verdict, err := evaluator.ParseJudgeVerdict(out.Content)
	if err != nil {
		slog.Warn("llm judge returned unusable verdict, falling back",
			"request_id", req.RequestID, "error", err)
		m.result = "invalid_response"
		m.checks = []validator.Check{{Name: "judge.overall", Skipped: true,
			Detail: "invalid judge response: " + truncateJudgeText(err.Error(), 200)}}
		return m
	}

	score := verdict.Score
	m.score, m.result = &score, verdict.Result
	m.reason, m.evidence = verdict.Reason, verdict.Evidence
	detail := fmt.Sprintf("score=%.0f; result=%s; model=%s; tokens=%d; cost=%.4f; reason=%s; evidence=%s",
		score, verdict.Result, out.Model, out.TotalTokens, out.Cost, verdict.Reason, verdict.Evidence)
	m.checks = []validator.Check{{
		Name:    "judge.overall",
		Passed:  verdict.Result == evaluator.JudgeResultPass,
		Skipped: verdict.Result == evaluator.JudgeResultInconclusive,
		Detail:  truncateJudgeText(detail, 1200),
	}}
	return m
}

func truncateJudgeText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

// finish 应用七态建议与升级决策、落库并异步触发画像刷新（全部 best-effort）。
func (s *QualityService) finish(ctx context.Context, req qiface.QualityRequest, res *qiface.QualityResult) (*qiface.QualityResult, error) {
	if len(res.Dimensions) == 0 {
		s.applyScoreProfile(ctx, req, res)
	}

	res.UpgradeDecision = Decide(res.Passed, res.FailureCategory)
	res.SuggestedAction = qtypes.SuggestAction(qtypes.SuggestionInput{
		Passed: res.Passed, Category: res.FailureCategory,
		Score: res.Score, JudgeResult: res.JudgeResult,
	})

	if s.results != nil && req.RequestRecordID != "" && req.CallRecordID != "" {
		rec := &repository.Record{
			RequestRecordID: req.RequestRecordID,
			CallRecordID:    req.CallRecordID,
			TenantID:        req.TenantID,
			ModelID:         req.ModelID,
			Score:           res.Score,
			Passed:          res.Passed,
			FailureCategory: res.FailureCategory,
			UpgradeDecision: res.UpgradeDecision,
			Details:         res.Checks,
			DurationMs:      res.DurationMs,
			TaskType:        res.TaskType,
			Complexity:      res.Complexity,
			SuggestedAction: res.SuggestedAction,
		}
		if err := s.results.Insert(ctx, rec); err != nil {
			slog.Warn("quality result insert failed", "error", err)
		} else if s.profileEvent != nil {
			// 画像刷新由 Worker 异步执行，失败不影响已完成的请求。
			key := rec.ID
			if key == "" {
				key = req.RequestRecordID + ":" + req.CallRecordID
			}
			if err := s.profileEvent.EmitProfileRefresh(ctx, req.TenantID, req.ModelID,
				res.TaskType, res.Complexity, key); err != nil {
				slog.Warn("quality profile refresh event failed", "error", err)
			}
		}
	}

	slog.Info("quality evaluated",
		"request_id", req.RequestID,
		"model_id", req.ModelID,
		"score", res.Score,
		"passed", res.Passed,
		"category", string(res.FailureCategory),
		"decision", string(res.UpgradeDecision),
		"action", string(res.SuggestedAction),
		"task_type", res.TaskType,
		"profile_samples", res.ProfileSamples,
		"duration_ms", res.DurationMs,
	)
	return res, nil
}

// applyScoreProfile 计算六维分；画像样本达阈值时以画像权重覆盖静态分。
// 显式单次权重（req.DimensionWeights）优先级最高，且只影响本次维度展示/评分，不触发画像覆盖。
func (s *QualityService) applyScoreProfile(ctx context.Context, req qiface.QualityRequest, res *qiface.QualityResult) {
	res.TaskType = effectiveTaskType(req)
	res.Complexity = req.Complexity
	weights := qtypes.DefaultDimensionWeights(res.TaskType)
	weighted := false

	if w, ok := qtypes.NormalizeDimensionWeights(req.DimensionWeights); ok {
		weights = w
		weighted = true // 单次显式权重也覆盖静态分
	} else if s.profiles != nil && req.TenantID != "" && req.ModelID != "" {
		p, err := s.profiles.Get(ctx, req.TenantID, req.ModelID, res.TaskType, res.Complexity)
		if err != nil {
			slog.Warn("quality profile lookup failed, using static weights",
				"request_id", req.RequestID, "error", err)
		} else if p != nil && p.SampleCount >= qtypes.MinSamplesForRouting {
			if w, ok := qtypes.NormalizeDimensionWeights(p.DimensionWeights); ok {
				weights = w
				res.ProfileVersion = p.ProfileVersion
				res.ProfileSamples = p.SampleCount
			}
		}
	}

	res.Dimensions = dimensionScores(res.Checks, weights)
	if weighted || res.ProfileSamples > 0 {
		res.Score = weightedDimensionScore(res.Dimensions)
	}
}

// effectiveTaskType 从显式 hint 或输出契约推断任务类型。
func effectiveTaskType(req qiface.QualityRequest) string {
	if req.TaskType != "" {
		return req.TaskType
	}
	if req.OutputFormat == "json" || req.JSONSchema != nil {
		return qtypes.TaskTypeJSON
	}
	if req.CodeLanguage != "" {
		return qtypes.TaskTypeCode
	}
	return qtypes.TaskTypeGeneral
}

// dimensionScores 把检查明细聚合为六维分数；无信号维度标记 skipped，不参与加权。
func dimensionScores(details []qtypes.CheckDetail, weights map[string]float64) []qtypes.DimensionScore {
	type acc struct{ passed, total int }
	byDim := make(map[qtypes.Dimension]*acc, len(qtypes.AllDimensions))
	for _, d := range details {
		if d.Skipped {
			continue
		}
		dim := qtypes.DimensionForCheck(d.Section, d.Name)
		a := byDim[dim]
		if a == nil {
			a = &acc{}
			byDim[dim] = a
		}
		a.total++
		if d.Passed {
			a.passed++
		}
	}
	out := make([]qtypes.DimensionScore, 0, len(qtypes.AllDimensions))
	for _, dim := range qtypes.AllDimensions {
		name := string(dim)
		ds := qtypes.DimensionScore{Name: name, Weight: weights[name], Skipped: true}
		if a := byDim[dim]; a != nil && a.total > 0 {
			ds.Score = round2(float64(a.passed) / float64(a.total) * 100)
			ds.Checks = a.total
			ds.Skipped = false
		}
		out = append(out, ds)
	}
	return out
}

// weightedDimensionScore 用维度权重计算 0-100 综合分；结构硬失败仍一票否决。
func weightedDimensionScore(dims []qtypes.DimensionScore) float64 {
	sumW, sum := 0.0, 0.0
	for _, d := range dims {
		if d.Name == string(qtypes.DimStructure) && !d.Skipped && d.Score < 100 {
			return 0
		}
		if d.Skipped || d.Weight <= 0 {
			continue
		}
		sumW += d.Weight
		sum += d.Weight * d.Score
	}
	if sumW == 0 {
		return 100
	}
	return round2(sum / sumW)
}

// --- 评分辅助 ---

// sectionScore 分段加权（structure 50 / semantic 30 / code 20），仅对存在检查的段归一化。
// 硬失败（structure 段任一非跳过失败）直接 0 分。
func sectionScore(details []qtypes.CheckDetail) float64 {
	type acc struct{ passed, total int }
	var sec = map[string]*acc{
		qtypes.SectionStructure: {}, qtypes.SectionSemantic: {}, qtypes.SectionCode: {},
	}
	for _, d := range details {
		if d.Skipped {
			continue
		}
		a := sec[d.Section]
		if a == nil {
			continue
		}
		a.total++
		if d.Passed {
			a.passed++
		}
	}

	weights := map[string]float64{
		qtypes.SectionStructure: qtypes.WeightStructure,
		qtypes.SectionSemantic:  qtypes.WeightSemantic,
		qtypes.SectionCode:      qtypes.WeightCode,
	}
	// 结构段任一非跳过失败 → 硬失败一票否决，总分 0
	if st := sec[qtypes.SectionStructure]; st.total > 0 && st.passed < st.total {
		return 0
	}

	sumW, sum := 0.0, 0.0
	for name, a := range sec {
		if a.total == 0 {
			continue
		}
		s := float64(a.passed) / float64(a.total) * 100
		sumW += weights[name]
		sum += weights[name] * s
	}
	if sumW == 0 {
		return 100 // 无可评估信号：视为通过（保守放行，不产生 UNKNOWN 噪声）
	}
	return round2(sum / sumW)
}

func applicableSections(details []qtypes.CheckDetail) int {
	n := 0
	seen := map[string]bool{}
	for _, d := range details {
		if !d.Skipped && !seen[d.Section] {
			seen[d.Section] = true
			n++
		}
	}
	return n
}

type codeTarget struct{ lang, code string }

// pickCode 选择用于编译检查的代码块：显式 hint 优先，否则取首个有语言标记的围栏块。
func pickCode(req qiface.QualityRequest) *codeTarget {
	blocks := validator.ExtractCodeBlocks(req.ModelOutput)
	if req.CodeLanguage != "" {
		for _, b := range blocks {
			if b.Language != "" {
				return &codeTarget{req.CodeLanguage, b.Content}
			}
		}
		return &codeTarget{req.CodeLanguage, req.ModelOutput}
	}
	for _, b := range blocks {
		lang := b.Language
		if lang == "" {
			lang = evaluator.InferLanguage(b.Content)
		}
		if lang != "" && lang != "json" && lang != "text" {
			return &codeTarget{lang, b.Content}
		}
	}
	return nil
}

func effectiveFormat(req qiface.QualityRequest) string {
	if req.OutputFormat != "" {
		return req.OutputFormat
	}
	if req.JSONSchema != nil {
		return "json"
	}
	return ""
}

func hasFailed(checks []validator.Check, name string) bool {
	for _, c := range checks {
		if c.Name == name && !c.Passed {
			return true
		}
	}
	return false
}

func anyFailed(checks []validator.Check) bool {
	for _, c := range checks {
		if !c.Passed && !c.Skipped {
			return true
		}
	}
	return false
}

// hasFailedDetails 检查已展开的 details 列表（json_schema 结果只存在于 details）。
func hasFailedDetails(details []qtypes.CheckDetail, name string) bool {
	for _, d := range details {
		if d.Name == name && !d.Passed && !d.Skipped {
			return true
		}
	}
	return false
}

func detailMessages(details []qtypes.CheckDetail) []string {
	var out []string
	for _, d := range details {
		if d.Passed || d.Skipped {
			continue
		}
		msg := d.Section + "." + d.Name
		if d.Detail != "" {
			msg += ": " + d.Detail
		}
		out = append(out, msg)
	}
	return out
}

func ms(t time.Time) int64 { return time.Since(t).Milliseconds() }

func round2(f float64) float64 {
	return float64(int64(f*100+0.5)) / 100
}

var _ qiface.QualityEvaluator = (*QualityService)(nil)
