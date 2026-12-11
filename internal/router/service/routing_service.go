// Package service 实现 Router 的 AUTO 路由决策主流程（README TASK-P07-001 八步管道）。
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"strings"
	"sync"
	"time"

	budgetiface "github.com/modelflow/modelflow/internal/budget/interface"
	costiface "github.com/modelflow/modelflow/internal/cost/interface"
	obsmetrics "github.com/modelflow/modelflow/internal/observability/metrics"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	"github.com/modelflow/modelflow/internal/router/algorithm"
	iface "github.com/modelflow/modelflow/internal/router/interface"
	"github.com/modelflow/modelflow/internal/router/repository"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/tokenizer"
)

// StrategyTTL 是策略缓存有效期（docs/06-router 建议 30-120s，取 30s）。
const StrategyTTL = 30 * time.Second

// 消费方小接口（README §6 端口；单测用内存 fake 满足）。
type (
	ModelLister interface {
		ListAll(ctx context.Context, tenantID string) ([]rtypes.ModelCandidate, error)
	}
	StrategyProvider interface {
		GetActive(ctx context.Context) (*rtypes.Strategy, error)
	}
	DecisionWriter interface {
		Insert(ctx context.Context, d *rtypes.DecisionLog) (string, error)
	}
	StatsReader interface {
		GetModelStats(ctx context.Context) (map[string]repository.ModelStats, error)
	}
	CircuitSnapshot interface {
		Snapshot() []providertypes.ProviderStatusSnapshot
	}
	// PrivacyReader 返回租户是否允许云端 Provider 参与路由（P1-4）。
	// 由装配层注入 repository.PrivacyRepo.AllowCloud；nil 时按"允许"处理。
	PrivacyReader interface {
		AllowCloud(ctx context.Context, tenantID string) bool
	}
)

// QualitySample 是单模型的历史质量表现（P08 质量引擎回灌，TASK-P08-007）。
type QualitySample struct {
	AvgScore float64 `json:"avg_score"`
	Samples  int     `json:"samples"`
}

// QualityReader 由装配层注入（闭包适配 Quality 模块的历史聚合），
// 避免 router ↔ quality 的包依赖。
type QualityReader func(ctx context.Context) (map[string]QualitySample, error)

// qualityCacheTTL 是质量历史缓存时长（docs/06-router：质量画像 30-120s）。
const qualityCacheTTL = 60 * time.Second

// RoutingService 是纯决策层：读取 DB/运行时快照，产出 RoutingPlan，不调用 Provider。
type RoutingService struct {
	models     ModelLister
	strategies StrategyProvider
	decisions  DecisionWriter
	stats      StatsReader
	circuit    CircuitSnapshot // 可为 nil
	cost       *algorithm.CostPredictor
	budget     budgetiface.BudgetManager // 可为 nil
	privacy    PrivacyReader             // 可为 nil（默认允许云端）
	// privacyEnforced 与 Feature.PrivacyEnforced 对齐；关闭时即使请求标敏感也不做隐私过滤。
	privacyEnforced bool
	// complexityCloud 控制复杂任务事前升云：Score/置信度达标时云候选优先。
	complexityCloud complexityCloudPolicy

	mu        sync.Mutex
	cached    *rtypes.Strategy
	fetchedAt time.Time

	qualityFn      QualityReader // 可为 nil
	qualityMin     int           // 参与评分的最小样本数
	qualityCached  map[string]QualitySample
	qualityFetched time.Time

	// M2 在线学习：配置与随机源受 mu 保护（rand.Rand 非并发安全）。
	learning algorithm.BanditConfig
	rng      *rand.Rand
}

// LearningConfig 由装配层按 MOMELFLOW_ROUTER_LEARNING_* 注入。
type LearningConfig struct {
	Enabled       bool
	ExploreRatio  float64
	MinSamples    int
	UCBScale      float64
	RewardQuality float64
	RewardCost    float64
	RewardLatency float64
	LockedModels  []string // 模型 ID 列表；这些模型不参与探索扰动
}

// SetLearning 配置在线学习。关闭时完全回退到确定性排序，零额外开销。
func (s *RoutingService) SetLearning(cfg LearningConfig) {
	locked := map[string]bool{}
	for _, id := range cfg.LockedModels {
		if id = strings.TrimSpace(id); id != "" {
			locked[id] = true
		}
	}
	if cfg.MinSamples <= 0 {
		cfg.MinSamples = qtypesMinSamplesDefault
	}
	if cfg.UCBScale < 0 {
		cfg.UCBScale = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.learning = algorithm.BanditConfig{
		Enabled:      cfg.Enabled,
		ExploreRatio: cfg.ExploreRatio,
		MinSamples:   cfg.MinSamples,
		UCBScale:     cfg.UCBScale,
		Reward: algorithm.RewardWeights{
			Quality: cfg.RewardQuality, Cost: cfg.RewardCost, Latency: cfg.RewardLatency,
		},
		LockedModels: locked,
	}
	s.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
}

func clampUnit(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// applyLearning 在确定性排序与硬升云之后做探索重排。
// 统计数据来自已有 stats_repo + 评分，不引入额外的进程内状态。
func (s *RoutingService) applyLearning(ranked []algorithm.OrderResult,
	modelStats map[string]repository.ModelStats, escalated bool,
) ([]algorithm.OrderResult, string, float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := s.learning
	if !cfg.Enabled || escalated || len(ranked) < 2 || s.rng == nil {
		return ranked, "", 0
	}
	states := make(map[string]algorithm.BanditState, len(ranked))
	totalSamples := 0
	for _, r := range ranked {
		st := modelStats[r.Metric.ModelID]
		mean := algorithm.JointReward(r.Score, cfg.Reward)
		if st.ReliabilitySamples > 0 {
			mean = mean*0.7 + clampUnit(st.SuccessRate)*0.3
		}
		states[r.Metric.ModelID] = algorithm.BanditState{Samples: st.ReliabilitySamples, Mean: mean}
		totalSamples += st.ReliabilitySamples
	}
	out, explored, mode, bonus := algorithm.ReorderByBandit(ranked, states, cfg, totalSamples, s.rng)
	if !explored {
		return ranked, "exploit", 0
	}
	return out, mode, bonus
}

func NewRoutingService(models ModelLister, strategies StrategyProvider, decisions DecisionWriter,
	stats StatsReader, circuit CircuitSnapshot, meter costiface.CostMeter, budget budgetiface.BudgetManager,
) *RoutingService {
	return &RoutingService{
		models:     models,
		strategies: strategies,
		decisions:  decisions,
		stats:      stats,
		circuit:    circuit,
		cost:       algorithm.NewCostPredictor(meter),
		budget:     budget,
	}
}

// InvalidateStrategyCache 使缓存立即失效（策略更新后由 handler 调用）。
func (s *RoutingService) InvalidateStrategyCache() {
	s.mu.Lock()
	s.cached = nil
	s.mu.Unlock()
}

// SetQualityReader 注入质量历史回灌（P08 TASK-P08-007）。minSamples 以下维持静态分。
func (s *RoutingService) SetQualityReader(qr QualityReader, minSamples int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.qualityFn = qr
	if minSamples > 0 {
		s.qualityMin = minSamples
	} else {
		s.qualityMin = qtypesMinSamplesDefault
	}
	s.qualityCached = nil
}

const qtypesMinSamplesDefault = 5

// complexityCloudPolicy 是复杂任务事前升云的策略参数（由配置注入）。
type complexityCloudPolicy struct {
	enabled        bool
	scoreThreshold float64
	minConfidence  float64
}

// SetComplexityCloud 配置事前升云策略。enabled=false 时完全保持既有排序。
func (s *RoutingService) SetComplexityCloud(enabled bool, scoreThreshold, minConfidence float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.complexityCloud = complexityCloudPolicy{
		enabled: enabled, scoreThreshold: scoreThreshold, minConfidence: minConfidence,
	}
}

// SetPrivacyPolicy 注入 P1-4 隐私策略。enforced=false 时 PrivacyReader 不被调用，
// 保持历史路由行为；reader=nil 时按"允许云端"处理。
func (s *RoutingService) SetPrivacyPolicy(enforced bool, reader PrivacyReader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.privacyEnforced = enforced
	s.privacy = reader
}

// allowCloud 读取租户云端开关，未注入或关闭时返回 true。
func (s *RoutingService) allowCloud(ctx context.Context, tenantID string) bool {
	s.mu.Lock()
	enforced, reader := s.privacyEnforced, s.privacy
	s.mu.Unlock()
	if !enforced || reader == nil {
		return true
	}
	return reader.AllowCloud(ctx, tenantID)
}

// qualityScores 合成每模型质量分：静态表为底，质量历史样本足够时覆盖。
func (s *RoutingService) qualityScores(ctx context.Context, strategy *rtypes.Strategy) map[string]float64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make(map[string]float64, len(strategy.QualityScores))
	for id, v := range strategy.QualityScores {
		out[id] = v
	}
	if s.qualityFn == nil {
		return out
	}
	if s.qualityCached == nil || time.Since(s.qualityFetched) > qualityCacheTTL {
		hist, err := s.qualityFn(ctx)
		if err != nil {
			slog.Warn("quality history read failed, using static scores", "error", err)
			if s.qualityCached == nil {
				return out
			}
			// 降级用旧缓存
		} else {
			s.qualityCached, s.qualityFetched = hist, time.Now()
		}
	}
	for id, sample := range s.qualityCached {
		if sample.Samples >= s.qualityMin {
			out[id] = sample.AvgScore
		}
	}
	return out
}

func (s *RoutingService) activeStrategy(ctx context.Context) (*rtypes.Strategy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cached != nil && time.Since(s.fetchedAt) < StrategyTTL {
		return s.cached, nil
	}
	strategy, err := s.strategies.GetActive(ctx)
	if err != nil {
		if s.cached != nil { // 降级：DB 故障时用过期缓存
			slog.Warn("strategy refresh failed, using stale cache", "error", err)
			return s.cached, nil
		}
		return nil, err
	}
	if strategy == nil {
		strategy = rtypes.DefaultStrategy()
	}
	s.cached, s.fetchedAt = strategy, time.Now()
	return strategy, nil
}

// Decide 执行八步决策管道并返回路由计划（TASK-P07-001）。
func (s *RoutingService) Decide(ctx context.Context, in iface.RoutingInput) (*iface.RoutingPlan, error) {
	started := time.Now()

	// 1. 策略（含权重与阈值）
	strategy, err := s.activeStrategy(ctx)
	if err != nil {
		return nil, fmt.Errorf("load routing strategy: %w", err)
	}
	if !strategy.Enabled {
		return nil, apperrors.New(apperrors.ErrRoutingDisabled, "AUTO routing is disabled by strategy", nil)
	}

	// 2. 候选模型（model_registry，不查 Provider 实时接口）
	cands, err := s.models.ListAll(ctx, in.TenantID)
	if err != nil {
		return nil, fmt.Errorf("list candidate models: %w", err)
	}
	if len(cands) == 0 {
		return nil, apperrors.New(apperrors.ErrNoCandidateModel, "no models registered for routing", nil)
	}

	// 3. 复杂度识别
	// 复杂度必须反映用户真实意图：优先用改写前原文（AnalysisMessages），
	// 避免五段式模板注入的"代码/必须/不得"等词污染信号计数与置信度。
	// 成本预测仍用改写后文本（in.Messages），与实际发给模型的 Prompt 一致。
	analysisMsgs := in.Messages
	if len(in.AnalysisMessages) > 0 {
		analysisMsgs = in.AnalysisMessages
	}
	tokens := estimateInputTokens(in)
	analysisTokens := estimateTokensOf(analysisMsgs)
	profile := algorithm.AnalyzeComplexity(analysisTokens, toAlgoMessages(analysisMsgs), in.Tools)
	expectedOut := strategy.ExpectedOutput(profile.Complexity)

	// 4. 能力过滤；6. 健康/熔断过滤 + 7. 硬约束过滤
	required := algorithm.RequiredCapabilities(profile)
	open := s.openCircuitProviders()
	stats := s.loadStats(ctx)
	qualityScores := s.qualityScores(ctx, strategy) // P08：质量历史优先于静态分
	tenantID := in.TenantID
	// P1-4：敏感请求 + 租户禁止云端 → 硬过滤云端候选。
	allowCloud := s.allowCloud(ctx, tenantID)
	sensitive := in.Sensitive
	privacyFiltered := 0

	var (
		logs    []rtypes.CandidateLog
		metrics []algorithm.CandidateMetrics
		byModel = map[string]*rtypes.ModelCandidate{}
		costOf  = map[string]float64{}
		latOf   = map[string]int64{}
	)

	for i := range cands {
		c := &cands[i]
		entry := rtypes.CandidateLog{
			ModelID: c.ModelID, ProviderID: c.ProviderID,
			ExternalModel: c.ExternalModel, ModelName: c.DisplayName,
		}

		if match := algorithm.MatchCapabilities(c, required); match.Excluded {
			entry.ExcludedReason = match.Reason
			logs = append(logs, entry)
			continue
		}

		// 成本预估（供预算硬约束与评分）
		cost, costKnown := s.cost.Predict(ctx, c.ModelID, tokens, expectedOut)

		reasons := algorithm.CheckHardConstraints(ctx, c, cost, algorithm.ConstraintInput{
			InputTokens:    tokens,
			ExpectedOutput: expectedOut,
			OpenProviders:  open,
			TenantID:       tenantID,
			BudgetCheck:    s.budgetCheckFn(tenantID),
			Sensitive:      sensitive,
			AllowCloud:     allowCloud,
		})
		if len(reasons) > 0 {
			entry.ExcludedReason = reasons[0]
			if strings.HasPrefix(reasons[0], "filtered_by=privacy") {
				privacyFiltered++
			}
			logs = append(logs, entry)
			continue
		}

		// 5. 四维原始指标
		sample := stats[c.ModelID]
		latency := algorithm.EstimateLatencyMs(strategy.LatencyColdStartMs,
			algorithm.LatencySample{EWMAms: sample.LatencyEWMAms, Samples: sample.LatencySamples})
		reliability := 1.0 // 冷启动默认满分
		if sample.ReliabilitySamples > 0 {
			reliability = sample.SuccessRate
		}
		quality, declared := qualityScores[c.ModelID]
		if !declared {
			quality = rtypes.DefaultQualityScore
		}

		entry.EstimatedCost = cost
		entry.EstimatedLatencyMs = latency
		logs = append(logs, entry)
		metrics = append(metrics, algorithm.CandidateMetrics{
			ModelID: c.ModelID, Quality: quality, Cost: cost, CostKnown: costKnown,
			LatencyMs: latency, Reliability: reliability,
		})
		byModel[c.ModelID] = c
		costOf[c.ModelID] = cost
		latOf[c.ModelID] = latency
	}

	if len(metrics) == 0 {
		return nil, apperrors.New(apperrors.ErrNoCandidateModel,
			fmt.Sprintf("no candidate passed filters for complexity=%s", profile.Complexity), nil)
	}

	// 8. 评分排序，取 Top-N（TASK-P07-007）
	// Score/置信度参与评分：复杂任务偏重质量，简单任务偏重成本/延迟；
	// 低置信度自动回退策略默认权重（见 algorithm.AdjustWeightsForTask）。
	effectiveWeights := strategy.Weights
	if profile.Result != nil {
		effectiveWeights = algorithm.AdjustWeightsForComplexity(
			strategy.Weights, profile.Complexity, profile.Result.Score, profile.Result.Confidence)
	} else {
		// 无 8 维评分时仍按复杂度等级施加 trivial 偏置（P1-6 四级制）。
		effectiveWeights = algorithm.AdjustWeightsForComplexity(
			strategy.Weights, profile.Complexity, 50, 0)
	}
	ranked := algorithm.Rank(metrics, effectiveWeights)
	// 事前升云：Score/置信度达标时把云候选整体提到本地之前（组内保持评分顺序）。
	// 没有云候选可用时保持原排序，避免无候选 400 或误伤隐私策略。
	s.mu.Lock()
	cloudPolicy := s.complexityCloud
	s.mu.Unlock()
	escalated := false
	// 升云触发（满足任一即可）：
	//   (1) 复杂度等级 complex —— 五信号硬判定，不受规则置信度影响。语义类复杂任务
	//       （推理/领域分析）的规则置信度天然只有 0.14-0.19，若只走评分路径会漏掉。
	//   (2) 8 维评分 >= 阈值 且 置信度 >= 门槛 —— 覆盖未达 complex 但信号明确的任务。
	// 无云候选时 reorderCloudFirst 返回 false，保持原排序，不产生 400 或云费用。
	complexLevel := profile.Complexity == rtypes.ComplexityComplex
	scorePath := profile.Result != nil &&
		profile.Result.Score >= cloudPolicy.scoreThreshold &&
		profile.Result.Confidence >= cloudPolicy.minConfidence
	// 代码任务细分：简单代码（单函数/小算法/明确转换）本地模型已实测胜任，
	// 即使 scorePath/complexLevel 达标也不事前升云，避免为简单代码付云费用；
	// 复杂代码（系统级/并发/多模块/长审查）主动升级为升云触发条件——这类任务
	// 常因五段式改写被稀释成 trivial/simple（信号词被改写掉），若只依赖
	// scorePath/complexLevel 会漏掉，故以分类结果独立触发。非代码任务不受影响。
	// 事后质量升级链路独立，简单代码若本地输出质量差仍会自动升级到云兜底。
	codeVerdict := algorithm.ClassifyCodeTask(profile, toAlgoMessages(analysisMsgs))
	simpleCode := codeVerdict.Class == algorithm.CodeTaskSimple
	complexCode := codeVerdict.Class == algorithm.CodeTaskComplex
	if cloudPolicy.enabled && !simpleCode && (complexLevel || scorePath || complexCode) {
		if reordered, ok := reorderCloudFirst(ranked, byModel); ok {
			ranked = reordered
			escalated = true
		}
	}
	// M2 在线学习：静态分为先验，命中探索概率时按 UCB 加分重排。
	// 硬升云（escalated）与人工锁定模型不参与扰动，保证关键业务可回滚。
	ranked, banditMode, banditScore := s.applyLearning(ranked, stats, escalated)
	if banditMode == "explore" {
		obsmetrics.RoutingBanditExplorationsTotal.With().Inc()
	}
	if len(ranked) > strategy.MaxCandidates {
		ranked = ranked[:strategy.MaxCandidates]
	}

	top := ranked[0]
	plan := &iface.RoutingPlan{
		Complexity:         string(profile.Complexity),
		Candidates:         make([]iface.ModelTarget, 0, len(ranked)),
		EstimatedCost:      top.Metric.Cost,
		EstimatedLatencyMs: top.Metric.LatencyMs,
	}
	for _, r := range ranked {
		c := byModel[r.Metric.ModelID]
		plan.Candidates = append(plan.Candidates, iface.ModelTarget{
			ModelID: c.ModelID, ProviderID: c.ProviderID,
			ExternalModel: c.ExternalModel, DisplayName: c.DisplayName,
			Reasoning: hasReasoningCapability(c.Capabilities),
		})
	}

	// 回填入选候选的评分明细到日志（顺序与 ranked 一致，置于未入选/被排除候选之前）
	byIndex := map[string]int{}
	for i := range logs {
		byIndex[logs[i].ModelID] = i
	}
	qualified := make([]rtypes.CandidateLog, 0, len(ranked))
	for _, r := range ranked {
		i := byIndex[r.Metric.ModelID]
		logs[i].Scores = &r.Score
		qualified = append(qualified, logs[i])
	}
	var excluded []rtypes.CandidateLog
	for _, l := range logs {
		if l.Scores == nil {
			excluded = append(excluded, l)
		}
	}

	// 9. 决策日志（best-effort，TASK-P07-010；M1 补结构化信号与置信度）
	taskScore, taskConfidence := 0.0, 0.0
	confidenceLevel := ""
	if profile.Result != nil {
		taskScore, taskConfidence = profile.Result.Score, profile.Result.Confidence
		confidenceLevel = string(profile.Result.ConfidenceLevel)
	}
	profileDesc := fmt.Sprintf("complexity=%s(signals=%d)", profile.Complexity, profile.SignalCount)
	if profile.Result != nil {
		profileDesc = fmt.Sprintf("complexity=%s(signals=%d,task_score=%.1f,conf=%.2f/%s)",
			profile.Complexity, profile.SignalCount, profile.Result.Score,
			profile.Result.Confidence, profile.Result.ConfidenceLevel)
	}
	reason := fmt.Sprintf("auto: %s, eligible=%d/%d, top=%s(score=%.2f)",
		profileDesc, len(metrics), len(cands),
		byModel[top.Metric.ModelID].ExternalModel, top.Score.Total)
	if privacyFiltered > 0 {
		reason += fmt.Sprintf(", filtered_by=privacy:%d_cloud_candidates", privacyFiltered)
	}
	if codeVerdict.Class != algorithm.CodeTaskNone {
		reason += fmt.Sprintf(", code_task=%s(score=%.0f,reasons=%s)",
			codeVerdict.Class, codeVerdict.Score, strings.Join(codeVerdict.Reasons, "|"))
	}
	if escalated {
		reason += ", escalated=complexity_cloud"
	}
	if banditMode != "" {
		reason += fmt.Sprintf(", bandit=%s(bonus=%.1f)", banditMode, banditScore)
	}
	dlog := &rtypes.DecisionLog{
		RequestRecordID: in.RequestRecordID,
		TenantID:        in.TenantID,
		TraceID:         in.TraceID,
		PromptSummary:   promptSummary(in.Messages),
		Complexity:      profile.Complexity,
		SelectedModelID: top.Metric.ModelID,
		FinalScore:      top.Score.Total,
		EstimatedCost:   top.Metric.Cost,
		DecisionReason:  reason,
		Candidates:      append(qualified, excluded...),
		DurationMs:      time.Since(started).Milliseconds(),
		DecidedAt:       started,
		TaskScore:       taskScore,
		TaskConfidence:  taskConfidence,
		ConfidenceLevel: confidenceLevel,
		SignalCount:     profile.SignalCount,
		Signals: &rtypes.TaskSignals{
			InputTokens: profile.InputTokens,
			LongPrompt:  profile.LongPrompt,
			NeedsCode:   profile.NeedsCode,
			MultiStep:   profile.MultiStep,
			NeedsJSON:   profile.NeedsJSON,
			NeedsTools:  profile.NeedsTools,
			NeedsVision: profile.NeedsVision,
		},
		BanditMode:  banditMode,
		BanditScore: banditScore,
	}
	decisionID, err := s.decisions.Insert(ctx, dlog)
	if err != nil {
		slog.Warn("router decision log insert failed", "error", err)
	}
	plan.DecisionID = decisionID
	obsmetrics.RoutingDecisionsTotal.With(string(profile.Complexity), "selected").Inc()
	// M1 结构化指标：request_id 不做标签，按请求追溯走 DB 与下面的结构化日志。
	if confidenceLevel != "" {
		obsmetrics.RoutingDecisionScore.With(string(profile.Complexity), confidenceLevel).Observe(taskScore)
		obsmetrics.RoutingDecisionConfidence.With(string(profile.Complexity)).Observe(taskConfidence)
	}

	slog.Info("routing decision",
		"request_id", in.RequestID,
		"decision_id", decisionID,
		"complexity", plan.Complexity,
		"task_score", taskScore,
		"confidence", taskConfidence,
		"confidence_level", confidenceLevel,
		"escalated", escalated,
		"bandit_mode", banditMode,
		"bandit_score", banditScore,
		"selected_model", byModel[top.Metric.ModelID].ExternalModel,
		"score", top.Score.Total,
		"eligible", len(metrics),
		"candidates", len(cands),
		"privacy_filtered", privacyFiltered,
		"duration_ms", time.Since(started).Milliseconds(),
	)
	return plan, nil
}

// reorderCloudFirst 把云候选整体提到本地候选之前，两组内部保持原评分顺序。
// 没有云候选时返回 ok=false，调用方保持原排序。
func reorderCloudFirst(ranked []algorithm.OrderResult, byModel map[string]*rtypes.ModelCandidate) ([]algorithm.OrderResult, bool) {
	cloud := make([]algorithm.OrderResult, 0, len(ranked))
	local := make([]algorithm.OrderResult, 0, len(ranked))
	for _, r := range ranked {
		c := byModel[r.Metric.ModelID]
		if c != nil && c.IsCloud {
			cloud = append(cloud, r)
		} else {
			local = append(local, r)
		}
	}
	if len(cloud) == 0 {
		return ranked, false
	}
	return append(cloud, local...), true
}

// budgetCheckFn 构造预算硬约束回调；仅预算不足错误排除候选，其他错误放行（best-effort）。
func (s *RoutingService) budgetCheckFn(tenantID string) func(context.Context, string, float64) error {
	if s.budget == nil {
		return nil
	}
	return func(ctx context.Context, _ string, estimatedCost float64) error {
		if estimatedCost <= 0 {
			return nil // 免费/无价格不做预算过滤
		}
		err := s.budget.Check(ctx, tenantID, estimatedCost)
		if err == nil {
			return nil
		}
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) && appErr.Code == apperrors.ErrBudgetExceeded {
			return err
		}
		slog.Warn("budget check failed, keeping candidate", "error", err)
		return nil
	}
}

func (s *RoutingService) openCircuitProviders() map[string]bool {
	if s.circuit == nil {
		return nil
	}
	open := map[string]bool{}
	for _, snap := range s.circuit.Snapshot() {
		if snap.Circuit == providertypes.CircuitOpen {
			open[snap.ProviderID] = true
		}
	}
	return open
}

func (s *RoutingService) loadStats(ctx context.Context) map[string]repository.ModelStats {
	if s.stats == nil {
		return map[string]repository.ModelStats{}
	}
	stats, err := s.stats.GetModelStats(ctx)
	if err != nil {
		slog.Warn("model stats unavailable, using cold start values", "error", err)
		return map[string]repository.ModelStats{}
	}
	return stats
}

func estimateInputTokens(in iface.RoutingInput) int {
	return estimateTokensOf(in.Messages)
}

// estimateTokensOf 估算给定消息的输入 Token，用于复杂度分析（LongPrompt 判定）。
func estimateTokensOf(msgs []iface.Message) int {
	tmsgs := make([]tokenizer.Message, 0, len(msgs))
	for _, m := range msgs {
		tmsgs = append(tmsgs, tokenizer.Message{Role: m.Role, Content: m.Content})
	}
	return tokenizer.EstimateChat(tmsgs, "")
}

func toAlgoMessages(msgs []iface.Message) []algorithm.Message {
	out := make([]algorithm.Message, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, algorithm.Message{Role: m.Role, Content: m.Content})
	}
	return out
}

// promptSummary 截取 Prompt 摘要（约 200 rune），不保存全文。
func promptSummary(msgs []iface.Message) string {
	var text string
	for _, m := range msgs {
		if m.Role == "user" {
			text = m.Content
			break
		}
	}
	if text == "" && len(msgs) > 0 {
		text = msgs[0].Content
	}
	runes := []rune(text)
	if len(runes) > 200 {
		text = string(runes[:200])
	}
	return text
}

// hasReasoningCapability 判断候选模型是否声明推理能力（兼容规范标签与历史短标签）。
// 用于把 reasoning 标记透传到执行层：云适配器据此对推理模型关闭思考，
// 避免大预算下思考吃满 max_tokens 导致 content 为空。
func hasReasoningCapability(caps []string) bool {
	for _, c := range caps {
		if c == rtypes.CapSupportsReasoning || c == "reasoning" || c == "thinking" {
			return true
		}
	}
	return false
}

var _ iface.Router = (*RoutingService)(nil)
