// Package app implements the Application layer: it connects the Gateway
// (HTTP interface) with the Provider module (real model calls).
package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	budgetiface "github.com/modelflow/modelflow/internal/budget/interface"
	costiface "github.com/modelflow/modelflow/internal/cost/interface"
	costtypes "github.com/modelflow/modelflow/internal/cost/types"
	"github.com/modelflow/modelflow/internal/database"
	gwife "github.com/modelflow/modelflow/internal/gateway/interface"
	"github.com/modelflow/modelflow/internal/observability/metrics"
	"github.com/modelflow/modelflow/internal/observability/tracing"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	qualityiface "github.com/modelflow/modelflow/internal/quality/interface"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
	routeriface "github.com/modelflow/modelflow/internal/router/interface"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/middleware"
	"github.com/modelflow/modelflow/pkg/tokenizer"
)

// defaultEstimateOutputTokens 是无 max_tokens 时的输出 Token 预估。
const defaultEstimateOutputTokens = 512

// reasoningThinkFloor 是小预算阈值：推理模型（qwen3.5/deepseek-r1 等）的
// <think> 阶段通常要吃掉 240~300 token，更小的 max_tokens 会导致 content 为空、
// finish_reason=length。低于等于该阈值时应用层显式关闭思考阶段（Ollama think:false），
// 让小预算真正用于回答；非推理模型忽略该参数，不受影响。
const reasoningThinkFloor = 256

// thinkingDisabledForBudget 判断本次请求是否应为小预算关闭推理模型的思考阶段。
func thinkingDisabledForBudget(maxTokens *int) bool {
	return maxTokens != nil && *maxTokens > 0 && *maxTokens <= reasoningThinkFloor
}

// providerExecutor 是 ChatService 依赖的 Provider 执行窄接口。
// *providerservice.ProviderManager 结构上满足；单测可用 fake 替换以验证故障转移。
type providerExecutor interface {
	Execute(ctx context.Context, providerID string, req providertypes.ProviderRequest) (*providertypes.ProviderResult, error)
	ExecuteStream(ctx context.Context, providerID string, req providertypes.ProviderRequest, chunkCh chan<- *providertypes.StreamChunk) error
	ListHealthy(ctx context.Context) ([]string, error)
}

// ChatService implements gateway/interface.ChatService using the Provider module.
//
// 记账链路（P03）：
//
//	Token 预估 → Cost.Predict → Budget.Reserve → Provider 调用
//	→ call_records → usage_ledger → Budget.Settle（失败则 Release）
//
// AUTO 路由链路（P07）：model == "auto" 时由 Router.Decide 产出候选序列，
// 逐候选执行；Provider 类可恢复错误自动切换下一候选（最多 max_candidates）。
//
// 记账与预算失败遵循 best-effort 原则，不会让已完成的模型响应失败；
// 唯一会阻断请求的是预算不足（402）。
// OutboxWriter 是 Application 写出补偿事件的窄接口。
// 由 internal/worker.Emitter 实现；nil 时失败仅记录日志（兼容未启用 Worker 的部署）。
type OutboxWriter interface {
	Emit(ctx context.Context, in *wtypes.CompensationInput) error
}

type ChatService struct {
	manager  providerExecutor
	db       *database.DB
	recorder *RequestRecorder
	meter    costiface.CostMeter
	budget   budgetiface.BudgetManager
	router   routeriface.Router            // nil = AUTO 路由关闭
	quality  qualityiface.QualityEvaluator // nil = 质量引擎关闭（Feature.QualityEngine）
	outbox   OutboxWriter                  // nil = 异步补偿关闭（写日志降级）
	// rewriter 在 AUTO 路由决策前用本地 AI 把用户输入改写成五段式结构化 Prompt。
	// nil = 关闭（默认），由 cmd/api 按 Feature.PromptOptimization + StructuredPromptRewrite 注入。
	rewriter       promptRewriter
	rewriteTimeout time.Duration // 结构化改写超时；0 使用 rewriter 默认值
	// autoBudget 对应 Feature.AutoBudget：关闭后跳过预算预留/结算/释放整条链路，
	// 避免运维设置 AUTO_BUDGET=false 后仍产生预留与扣费（F1-4）。默认 true 保持兼容。
	autoBudget bool
	// cache 是网关精确响应缓存（nil = 关闭）。命中时跳过整条记账链路，
	// 因此缓存命中不产生 usage_ledger / budget 记录。
	cache ResponseCache
	// tracer 是 OTLP 链路追踪器（nil = 关闭，零开销）。
	tracer *tracing.Tracer
}

// SetTracer 注入 OTLP 追踪器（nil = 关闭）。所有 span 操作对 nil tracer 安全。
func (s *ChatService) SetTracer(t *tracing.Tracer) {
	s.tracer = t
}

// startSpan 借助 *Tracer 的 nil-safe 方法：tracer 为 nil 时 Start 返回
// ctx 与 noop span，不会让调用点出现 nil 接口 panic。
func (s *ChatService) startSpan(ctx context.Context, name string, attrs ...tracing.Attr) (context.Context, tracing.Span) {
	return s.tracer.Start(ctx, name, attrs...)
}

// SetOutbox 注入 Outbox 写入器，启用失败补偿。
func (s *ChatService) SetOutbox(outbox OutboxWriter) {
	s.outbox = outbox
}

// SetAutoBudget 控制是否启用调用前预算预留/结算（Feature.AutoBudget）。
// 默认构造为 true；显式关闭后 reserve 直接返回空 ID，整条记账链路 no-op。
func (s *ChatService) SetAutoBudget(enabled bool) {
	s.autoBudget = enabled
}

// SetResponseCache 注入响应缓存（nil = 关闭）。缓存命中直接回放响应，
// 不写 request_records / call_records / usage_ledger，也不扣预算。
func (s *ChatService) SetResponseCache(cache ResponseCache) {
	s.cache = cache
}

// NewChatService creates a real ChatService backed by registered providers.
// meter / budget / router / quality 可以为 nil（关闭对应能力）。
func NewChatService(manager providerExecutor, db *database.DB,
	meter costiface.CostMeter, budget budgetiface.BudgetManager,
	router routeriface.Router, quality qualityiface.QualityEvaluator) *ChatService {
	return &ChatService{
		manager:    manager,
		db:         db,
		recorder:   NewRequestRecorder(db),
		meter:      meter,
		budget:     budget,
		router:     router,
		quality:    quality,
		autoBudget: true, // 默认开启，cmd/api 可按 Feature.AutoBudget 覆盖
	}
}

// ChatCompletion executes a non-streaming chat completion through the resolved provider.
func (s *ChatService) ChatCompletion(ctx context.Context, req gwife.ChatRequest) (*gwife.ChatResponse, error) {
	ctx, span := s.startSpan(ctx, "chat.completion",
		tracing.Attr{Key: "request.id", Value: req.RequestID},
		tracing.Attr{Key: "model", Value: req.Model},
		tracing.Attr{Key: "tenant.id", Value: req.TenantID},
	)
	defer span.End()

	cacheKey, cacheable := responseCacheKey(req)
	if cacheable {
		tenant := req.TenantID
		if tenant == "" {
			tenant = defaultTenantID
		}
		if entry := s.cacheGet(ctx, tenant, cacheKey, "completion"); entry != nil {
			if resp, ok := decodeCachedCompletion(entry.Response, req); ok {
				metrics.ResponseCacheHitsTotal.With("completion").Inc()
				slog.Info("response cache hit", "request_id", req.RequestID, "model", req.Model)
				return resp, nil
			}
		}
		metrics.ResponseCacheMissesTotal.With("completion").Inc()
	}

	rec := s.recorder.Start(ctx, req.TenantID, req.APIKeyID, req.RequestID)
	startedAt := time.Now()

	// 结构化改写只作用于 AUTO 请求，且必须在 router.Decide 之前。
	// 改写前的原文经 context 注入，供复杂度分析使用；改写后的文本只用于
	// 发给真实模型与成本预估（模板词不得污染复杂度信号）。
	ctx = withRawMessages(ctx, req.Messages)
	s.rewriteForAuto(ctx, &req)

	if strings.EqualFold(req.Model, "auto") && s.router != nil {
		resp, err := s.chatAuto(ctx, req, rec, startedAt)
		if err == nil && resp != nil {
			s.rememberCompletion(ctx, req, cacheKey, resp, resp.Usage.PromptTokens,
				resp.Usage.CompletionTokens, 0)
		}
		return resp, err
	}

	route, err := s.resolve(ctx, req.Model)
	if err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		return nil, err
	}

	// 调用前：Token 预估 → 费用预估 → 预算预留
	estInput, estOutput := estimateRequest(req)
	reservationID, err := s.reserve(ctx, req.TenantID, rec, route, estInput, estOutput)
	if err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		return nil, err
	}

	result, err := s.manager.Execute(ctx, route.providerID,
		toProviderRequest(req, route.externalModel, false, route.reasoning))
	if err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		s.recordCall(ctx, rec, route, nil, err, startedAt)
		s.release(ctx, reservationID)
		return nil, err
	}

	callID := s.recordCall(ctx, rec, route, result, nil, startedAt)

	in, out, total, precision := effectiveUsage(req, result.Content,
		result.InputTokens, result.OutputTokens, result.TotalTokens, result.TokenPrecision)
	s.recordUsage(ctx, req.TenantID, rec, route, callID, in, out, total, result.CachedTokens, precision)
	s.settle(ctx, reservationID, route, in, out)

	// P08：显式指定模型时无候选序列，UPGRADE_NEEDED 降级为警告交付。
	var warnings []string
	if qRes := s.evaluateOutput(ctx, req, rec, route, callID, result.Content); qRes != nil {
		if qRes.UpgradeDecision != qtypes.DecisionContinue {
			msg := qualityWarningMessage(qRes)
			if qRes.UpgradeDecision == qtypes.DecisionUpgradeNeeded {
				msg += "; no upgrade candidates for explicit model"
			}
			warnings = append(warnings, msg)
		}
	}

	s.recorder.Finish(ctx, rec, "succeeded", "", "")

	slog.Info("provider call completed",
		"request_id", req.RequestID,
		"provider_id", route.providerID,
		"model", route.externalModel,
		"latency_ms", result.LatencyMs,
		"token_precision", precision,
		"input_tokens", in,
		"output_tokens", out,
	)

	resp := buildCompletion(req.RequestID, req.Model, result, in, out, total, warnings,
		thinkingDisabledForBudget(req.MaxTokens))
	s.rememberCompletion(ctx, req, cacheKey, resp, in, out, result.CachedTokens)
	return resp, nil
}

// chatAuto 执行 AUTO 路由的非流式请求：按候选顺序尝试，可恢复错误时故障转移（TASK-P07-009）。
func (s *ChatService) chatAuto(ctx context.Context, req gwife.ChatRequest,
	rec *RequestRecord, startedAt time.Time) (*gwife.ChatResponse, error) {

	plan, err := s.router.Decide(ctx, buildRoutingInput(ctx, req, rec))
	if err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		return nil, err
	}

	estInput, estOutput := estimateRequest(req)
	var lastErr error

	for i, cand := range plan.Candidates {
		attempt := i + 1
		rt := &route{providerID: cand.ProviderID, externalModel: cand.ExternalModel, modelID: cand.ModelID, reasoning: cand.Reasoning}
		callType := "primary"
		if attempt > 1 {
			callType = "retry"
		}

		reservationID, err := s.reserve(ctx, req.TenantID, rec, rt, estInput, estOutput)
		if err != nil { // 预算不足等预留错误：终止整个转移循环
			code, msg := errorInfo(err)
			s.recorder.Finish(ctx, rec, "failed", code, msg)
			return nil, err
		}

		attemptStart := time.Now()
		result, callErr := s.manager.Execute(ctx, rt.providerID,
			toProviderRequest(req, rt.externalModel, false, rt.reasoning))
		callID := s.recordCallAttempt(ctx, rec, rt, result, callErr, attemptStart, attempt, plan.DecisionID, "", callType)

		if callErr == nil {
			in, out, total, precision := effectiveUsage(req, result.Content,
				result.InputTokens, result.OutputTokens, result.TotalTokens, result.TokenPrecision)
			s.recordUsage(ctx, req.TenantID, rec, rt, callID, in, out, total, result.CachedTokens, precision)
			s.settle(ctx, reservationID, rt, in, out)

			warnings := []string{fmt.Sprintf("routed to %s (%s, attempt %d)", rt.externalModel, plan.Complexity, attempt)}
			if w := promptRewriteWarning(req.Metadata); w != "" {
				warnings = append(warnings, w)
			}

			// P08：质量评估；UPGRADE_NEEDED 且还有候选 → 升级重选一次（TASK-P08-006）
			qRes := s.evaluateOutput(ctx, req, rec, rt, callID, result.Content)
			if qRes != nil {
				if qRes.UpgradeDecision == qtypes.DecisionUpgradeNeeded && i+1 < len(plan.Candidates) {
					return s.upgradeAttempt(ctx, req, rec, plan, i, attempt,
						estInput, estOutput, callID, rt, result, qRes)
				}
				if qRes.UpgradeDecision != qtypes.DecisionContinue {
					warnings = append(warnings, qualityWarningMessage(qRes))
				}
			}

			s.recorder.Finish(ctx, rec, "succeeded", "", "")
			slog.Info("auto routing completed",
				"request_id", req.RequestID,
				"decision_id", plan.DecisionID,
				"complexity", plan.Complexity,
				"provider_id", rt.providerID,
				"model", rt.externalModel,
				"attempt", attempt,
				"latency_ms", result.LatencyMs,
			)

			return buildCompletion(req.RequestID, rt.externalModel, result, in, out, total, warnings,
				thinkingDisabledForBudget(req.MaxTokens)), nil
		}

		// 失败：释放预留，判断是否可切换
		s.release(ctx, reservationID)
		lastErr = callErr
		if ctx.Err() != nil || !switchableError(callErr) {
			code, msg := errorInfo(callErr)
			s.recorder.Finish(ctx, rec, "failed", code, msg)
			return nil, callErr
		}
		slog.Warn("auto routing failover to next candidate",
			"request_id", req.RequestID,
			"failed_provider", rt.providerID,
			"failed_model", rt.externalModel,
			"attempt", attempt,
			"error", callErr,
		)
	}

	code, msg := errorInfo(lastErr)
	s.recorder.Finish(ctx, rec, "failed", code, msg)
	return nil, lastErr
}

// chatAutoStream 是 AUTO 路由的流式版本。
// 护栏：任何 chunk 已转发给用户后禁止跨模型切换（避免拼接两个模型的输出）。
func (s *ChatService) chatAutoStream(ctx context.Context, req gwife.ChatRequest,
	rec *RequestRecord, startedAt time.Time, chunkCh chan<- *gwife.ChatChunk) error {

	plan, err := s.router.Decide(ctx, buildRoutingInput(ctx, req, rec))
	if err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		return err
	}

	estInput, estOutput := estimateRequest(req)
	id := completionID(req.RequestID)
	created := time.Now().Unix()
	var lastErr error

	for i, cand := range plan.Candidates {
		attempt := i + 1
		rt := &route{providerID: cand.ProviderID, externalModel: cand.ExternalModel, modelID: cand.ModelID, reasoning: cand.Reasoning}
		callType := "primary"
		if attempt > 1 {
			callType = "retry"
		}

		reservationID, err := s.reserve(ctx, req.TenantID, rec, rt, estInput, estOutput)
		if err != nil {
			code, msg := errorInfo(err)
			s.recorder.Finish(ctx, rec, "failed", code, msg)
			return err
		}

		attemptStart := time.Now()
		providerCh := make(chan *providertypes.StreamChunk, 16)
		errCh := make(chan error, 1)
		go func() {
			errCh <- s.manager.ExecuteStream(ctx, rt.providerID,
				toProviderRequest(req, rt.externalModel, true, rt.reasoning), providerCh)
		}()

		var inputTokens, outputTokens, totalTokens, cachedTokens int
		var finishReason string
		var content strings.Builder
		forwarded := false

		failAttempt := func(cause error) {
			s.recordCallAttempt(ctx, rec, rt, &providertypes.ProviderResult{
				InputTokens:  inputTokens,
				OutputTokens: outputTokens,
				TotalTokens:  totalTokens,
				LatencyMs:    time.Since(attemptStart).Milliseconds(),
			}, cause, attemptStart, attempt, plan.DecisionID, "", callType)
			s.release(ctx, reservationID)
		}

		for chunk := range providerCh {
			select {
			case <-ctx.Done():
				failAttempt(ctx.Err())
				code, msg := errorInfo(ctx.Err())
				s.recorder.Finish(ctx, rec, "failed", code, msg)
				return ctx.Err()
			default:
			}

			if chunk.InputTokens > 0 {
				inputTokens = chunk.InputTokens
			}
			if chunk.OutputTokens > 0 {
				outputTokens = chunk.OutputTokens
			}
			if chunk.InputTokens > 0 || chunk.OutputTokens > 0 {
				totalTokens = inputTokens + outputTokens
			}
			if chunk.CachedTokens > 0 {
				cachedTokens = chunk.CachedTokens
			}
			if chunk.FinishReason != "" {
				finishReason = chunk.FinishReason
			}
			content.WriteString(chunk.Delta)

			if chunk.Delta == "" && !chunk.Final && chunk.FinishReason == "" {
				continue
			}

			out := &gwife.ChatChunk{
				ID:      id,
				Object:  "chat.completion.chunk",
				Created: created,
				Model:   rt.externalModel,
				Choices: []gwife.ChunkChoice{
					{Index: 0, Delta: gwife.Message{Role: "assistant", Content: chunk.Delta},
						FinishReason: chunk.FinishReason},
				},
			}
			select {
			case <-ctx.Done():
				failAttempt(ctx.Err())
				code, msg := errorInfo(ctx.Err())
				s.recorder.Finish(ctx, rec, "failed", code, msg)
				return ctx.Err()
			case chunkCh <- out:
				forwarded = true
				collectCacheChunk(ctx, out)
			}
		}

		if streamErr := <-errCh; streamErr != nil {
			failAttempt(streamErr)
			lastErr = streamErr
			if forwarded || ctx.Err() != nil || !switchableError(streamErr) {
				code, msg := errorInfo(streamErr)
				s.recorder.Finish(ctx, rec, "failed", code, msg)
				return streamErr
			}
			slog.Warn("streaming failover to next candidate before first chunk",
				"request_id", req.RequestID,
				"failed_provider", rt.providerID,
				"failed_model", rt.externalModel,
				"attempt", attempt,
				"error", streamErr,
			)
			continue
		}

		callID := s.recordCallAttempt(ctx, rec, rt, &providertypes.ProviderResult{
			InputTokens:  inputTokens,
			OutputTokens: outputTokens,
			TotalTokens:  totalTokens,
			LatencyMs:    time.Since(attemptStart).Milliseconds(),
			FinishReason: finishReason,
		}, nil, attemptStart, attempt, plan.DecisionID, "", callType)

		in, out, total, precision := effectiveUsage(req, content.String(),
			inputTokens, outputTokens, totalTokens, "")
		s.recordUsage(ctx, req.TenantID, rec, rt, callID, in, out, total, cachedTokens, precision)
		s.settle(ctx, reservationID, rt, in, out)

		// P08：流式内容已完整转发，质量结果仅落库与记录，不升级、不回流 SSE（README §6）。
		// 评估异常只影响 quality_results，不影响已成功的流式响应。
		_ = s.evaluateOutput(ctx, req, rec, rt, callID, content.String())

		// 按 OpenAI stream_options.include_usage 约定，在内容帧之后、[DONE] 之前
		// 输出独立 usage 帧；Choices 为空数组，Usage 与账本口径一致。
		emitStreamUsage(ctx, chunkCh, req, id, created, rt.externalModel, in, out, total)

		s.recorder.Finish(ctx, rec, "succeeded", "", "")
		slog.Info("auto routing stream completed",
			"request_id", req.RequestID,
			"decision_id", plan.DecisionID,
			"model", rt.externalModel,
			"attempt", attempt,
		)
		return nil
	}

	code, msg := errorInfo(lastErr)
	s.recorder.Finish(ctx, rec, "failed", code, msg)
	return lastErr
}

// switchableError 判断错误是否允许切换候选模型：Provider 可恢复错误
// （不可用/超时/限流）以及模型级错误（model_not_found —— 云候选名配错、
// 账号无权限或模型下架时上游返回 404）都切换下一候选，让本地模型兜底。
// 预算、鉴权、参数、内容安全等错误一律终止：这类错误通常对所有候选一致，
// 继续切换只会放大延迟并掩盖真实原因。
func switchableError(err error) bool {
	if err == nil {
		return false
	}
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		switch appErr.Code {
		case apperrors.ErrProviderUnavailable, apperrors.ErrProviderTimeout,
			apperrors.ErrProviderRateLimited, apperrors.ErrModelNotFound:
			return true
		}
	}
	return false
}

// buildRoutingInput 组装 Router 决策输入。
func buildRoutingInput(ctx context.Context, req gwife.ChatRequest, rec *RequestRecord) routeriface.RoutingInput {
	msgs := make([]routeriface.Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, routeriface.Message{Role: m.Role, Content: m.Content})
	}
	// 复杂度分析用改写前原文，避免五段式模板词污染信号计数。
	// 未注入（如显式模型、直接单测）时为空，router 自动回退到 Messages。
	var analysisMsgs []routeriface.Message
	if raw := rawMessagesFrom(ctx); len(raw) > 0 {
		analysisMsgs = make([]routeriface.Message, 0, len(raw))
		for _, m := range raw {
			analysisMsgs = append(analysisMsgs, routeriface.Message{Role: m.Role, Content: m.Content})
		}
	}
	var recordID string
	if rec != nil {
		recordID = rec.ID
	}
	return routeriface.RoutingInput{
		RequestRecordID:  recordID,
		RequestID:        req.RequestID,
		TraceID:          middleware.TraceIDFromContext(ctx),
		TenantID:         req.TenantID,
		Messages:         msgs,
		AnalysisMessages: analysisMsgs,
		Tools:            len(req.Tools),
		Sensitive:        isSensitiveRequest(req.Metadata),
	}
}

// isSensitiveRequest 从 OpenAI 兼容 metadata 读取敏感度标记（P1-4）。
// 支持三种写法：
//   - metadata.modelflow_privacy.sensitive = true
//   - metadata.sensitivity = "restricted" | "confidential" | "secret" | "sensitive"
//   - metadata.sensitive = true
func isSensitiveRequest(md map[string]any) bool {
	if len(md) == 0 {
		return false
	}
	if b, ok := md["sensitive"].(bool); ok && b {
		return true
	}
	switch s := strings.ToLower(fmt.Sprint(md["sensitivity"])); s {
	case "restricted", "confidential", "secret", "sensitive", "pii", "high":
		return true
	}
	if privacy, ok := md["modelflow_privacy"].(map[string]any); ok {
		if b, ok := privacy["sensitive"].(bool); ok && b {
			return true
		}
		switch s := strings.ToLower(fmt.Sprint(privacy["sensitivity"])); s {
		case "restricted", "confidential", "secret", "sensitive", "pii", "high":
			return true
		}
	}
	return false
}

// recordCall writes a call_records row for the attempt (best-effort).
func (s *ChatService) recordCall(ctx context.Context, rec *RequestRecord, rt *route,
	result *providertypes.ProviderResult, callErr error, startedAt time.Time) string {
	return s.recordCallAttempt(ctx, rec, rt, result, callErr, startedAt, 1, "", "", "primary")
}

// recordCallAttempt 记录一次带 attempt 编号、父调用（质量升级血缘）与路由决策关联的调用。
func (s *ChatService) recordCallAttempt(ctx context.Context, rec *RequestRecord, rt *route,
	result *providertypes.ProviderResult, callErr error, startedAt time.Time,
	attempt int, decisionID, parentCallID, callType string) string {
	if rec == nil {
		return ""
	}
	in := CallRecordInput{
		RequestRecordID:  rec.ID,
		RouterDecisionID: decisionID,
		ParentCallID:     parentCallID,
		ProviderID:       rt.providerID,
		ModelID:          rt.modelID,
		AttemptNumber:    attempt,
		CallType:         callType,
		Status:           callStatus(callErr),
		StartedAt:        startedAt,
	}
	if result != nil {
		in.InputTokens = result.InputTokens
		in.OutputTokens = result.OutputTokens
		in.TotalTokens = result.TotalTokens
		in.LatencyMs = result.LatencyMs
	} else {
		in.LatencyMs = time.Since(startedAt).Milliseconds()
	}
	return s.recorder.RecordCall(ctx, in)
}

// ChatCompletionStream executes a streaming chat completion and forwards chunks.
func (s *ChatService) ChatCompletionStream(ctx context.Context, req gwife.ChatRequest, chunkCh chan<- *gwife.ChatChunk) error {
	defer close(chunkCh)

	cacheKey, cacheable := responseCacheKey(req)
	if cacheable {
		tenant := req.TenantID
		if tenant == "" {
			tenant = defaultTenantID
		}
		if entry := s.cacheGet(ctx, tenant, cacheKey, "stream"); entry != nil {
			if chunks, ok := decodeCachedChunks(entry.Chunks, req); ok {
				metrics.ResponseCacheHitsTotal.With("stream").Inc()
				slog.Info("response cache hit", "request_id", req.RequestID, "model", req.Model, "stream", true)
				replayCachedStream(ctx, chunkCh, chunks)
				return nil
			}
		}
		metrics.ResponseCacheMissesTotal.With("stream").Inc()
	}
	ctx = withCacheChunkCollector(ctx)

	rec := s.recorder.Start(ctx, req.TenantID, req.APIKeyID, req.RequestID)
	startedAt := time.Now()

	// 流式 AUTO 同样先做结构化改写；失败降级原文。
	// 与非流式一致：改写前原文供复杂度分析，改写后文本用于模型调用与成本。
	ctx = withRawMessages(ctx, req.Messages)
	s.rewriteForAuto(ctx, &req)

	if strings.EqualFold(req.Model, "auto") && s.router != nil {
		err := s.chatAutoStream(ctx, req, rec, startedAt, chunkCh)
		if err == nil {
			s.rememberStream(ctx, req, cacheKey, cachedChunksFrom(ctx), 0, 0, 0)
		}
		return err
	}

	route, err := s.resolve(ctx, req.Model)
	if err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		return err
	}

	estInput, estOutput := estimateRequest(req)
	reservationID, err := s.reserve(ctx, req.TenantID, rec, route, estInput, estOutput)
	if err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		return err
	}

	providerCh := make(chan *providertypes.StreamChunk, 16)
	errCh := make(chan error, 1)

	go func() {
		errCh <- s.manager.ExecuteStream(ctx, route.providerID,
			toProviderRequest(req, route.externalModel, true, route.reasoning), providerCh)
	}()

	id := completionID(req.RequestID)
	created := time.Now().Unix()

	var inputTokens, outputTokens, totalTokens, cachedTokens int
	var finishReason string
	var content strings.Builder

	for chunk := range providerCh {
		select {
		case <-ctx.Done():
			code, msg := errorInfo(ctx.Err())
			s.recorder.Finish(ctx, rec, "failed", code, msg)
			s.recordCall(ctx, rec, route, &providertypes.ProviderResult{
				LatencyMs: time.Since(startedAt).Milliseconds(),
			}, ctx.Err(), startedAt)
			s.release(ctx, reservationID)
			return ctx.Err()
		default:
		}

		if chunk.InputTokens > 0 {
			inputTokens = chunk.InputTokens
		}
		if chunk.OutputTokens > 0 {
			outputTokens = chunk.OutputTokens
		}
		if chunk.InputTokens > 0 || chunk.OutputTokens > 0 {
			totalTokens = inputTokens + outputTokens
		}
		if chunk.CachedTokens > 0 {
			cachedTokens = chunk.CachedTokens
		}
		if chunk.FinishReason != "" {
			finishReason = chunk.FinishReason
		}
		content.WriteString(chunk.Delta)

		if chunk.Delta == "" && !chunk.Final && chunk.FinishReason == "" {
			continue
		}

		out := &gwife.ChatChunk{
			ID:      id,
			Object:  "chat.completion.chunk",
			Created: created,
			Model:   req.Model,
			Choices: []gwife.ChunkChoice{
				{
					Index: 0,
					Delta: gwife.Message{
						Role:    "assistant",
						Content: chunk.Delta,
					},
					FinishReason: chunk.FinishReason,
				},
			},
		}
		select {
		case <-ctx.Done():
			s.release(ctx, reservationID)
			return ctx.Err()
		case chunkCh <- out:
			collectCacheChunk(ctx, out)
		}
	}

	if err := <-errCh; err != nil {
		code, msg := errorInfo(err)
		s.recorder.Finish(ctx, rec, "failed", code, msg)
		s.recordCall(ctx, rec, route, &providertypes.ProviderResult{
			InputTokens:  inputTokens,
			OutputTokens: outputTokens,
			TotalTokens:  totalTokens,
			LatencyMs:    time.Since(startedAt).Milliseconds(),
		}, err, startedAt)
		s.release(ctx, reservationID)
		return err
	}

	callID := s.recordCall(ctx, rec, route, &providertypes.ProviderResult{
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
		TotalTokens:  totalTokens,
		LatencyMs:    time.Since(startedAt).Milliseconds(),
		FinishReason: finishReason,
	}, nil, startedAt)

	in, out, total, precision := effectiveUsage(req, content.String(),
		inputTokens, outputTokens, totalTokens, "")
	s.recordUsage(ctx, req.TenantID, rec, route, callID, in, out, total, cachedTokens, precision)
	s.settle(ctx, reservationID, route, in, out)

	// P08：流式已完整交付，质量结果仅落库与记录（不升级、不改响应）。
	_ = s.evaluateOutput(ctx, req, rec, route, callID, content.String())

	emitStreamUsage(ctx, chunkCh, req, id, created, req.Model, in, out, total)
	s.rememberStream(ctx, req, cacheKey, cachedChunksFrom(ctx), in, out, cachedTokens)

	s.recorder.Finish(ctx, rec, "succeeded", "", "")

	return nil
}

// --- 记账与预算 ---

// reserve 调用前预留预算，返回 reservation ID。
// 仅预算不足（402）会返回错误阻断请求；其他失败降级为不预留。
func (s *ChatService) reserve(ctx context.Context, tenantID string, rec *RequestRecord,
	rt *route, estInput, estOutput int) (string, error) {
	if !s.autoBudget || s.budget == nil || s.meter == nil || rec == nil || rt.modelID == "" {
		return "", nil
	}

	pred, err := s.meter.Predict(ctx, rt.modelID, estInput, estOutput)
	if err != nil {
		slog.Warn("cost prediction failed, skipping budget reservation",
			"model_id", rt.modelID, "error", err)
		return "", nil
	}
	if pred.TotalCost <= 0 {
		return "", nil // 免费模型或未配置价格
	}

	if tenantID == "" {
		tenantID = defaultTenantID
	}
	res, err := s.budget.Reserve(ctx, tenantID, rec.ID, pred.TotalCost)
	if err != nil {
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) && appErr.Code == apperrors.ErrBudgetExceeded {
			slog.Warn("budget exceeded, request rejected",
				"tenant_id", tenantID, "estimated_cost", pred.TotalCost)
			return "", err
		}
		slog.Warn("budget reservation failed, continuing without reservation",
			"tenant_id", tenantID, "error", err)
		return "", nil
	}
	return res.ID, nil
}

// settle 调用成功后按实际用量结算预留。
func (s *ChatService) settle(ctx context.Context, reservationID string, rt *route, in, out int) {
	if reservationID == "" || s.budget == nil || s.meter == nil || rt.modelID == "" {
		return
	}
	actualCost := 0.0
	if pred, err := s.meter.Predict(ctx, rt.modelID, in, out); err == nil {
		actualCost = pred.TotalCost
	}
	if err := s.budget.Settle(ctx, reservationID, actualCost); err != nil {
		slog.Warn("budget settlement failed, queuing compensation",
			"reservation_id", reservationID, "error", err)
		s.emitCompensation(ctx, &wtypes.CompensationInput{
			EventType:      wtypes.EventBudgetSettleFailed,
			AggregateType:  "budget_reservation",
			AggregateID:    reservationID,
			IdempotencyKey: "settle:" + reservationID,
			Payload: map[string]any{
				"reservation_id": reservationID,
				"actual_cost":    actualCost,
				"error":          err.Error(),
			},
			TaskType: wtypes.TaskLedgerSettleRetry,
			TaskPayload: handlerSettlePayload{
				ReservationID: reservationID, ActualCost: actualCost,
			},
		})
	}
}

// release 调用失败后释放预留。
//
// 关键（F1-6）：本方法常在 ctx.Done() 分支被调用（SSE 客户端断开）。
// 若沿用已取消的 ctx，Release 的 SQL 与补偿 Outbox 都会立即失败，预留最长挂 15 分钟。
// 因此这里统一用无取消语义 + 独立超时执行，保证断流也能即时释放。
func (s *ChatService) release(ctx context.Context, reservationID string) {
	if reservationID == "" || s.budget == nil {
		return
	}
	bgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.budget.Release(bgCtx, reservationID); err != nil {
		slog.Warn("budget release failed, queuing compensation",
			"reservation_id", reservationID, "error", err)
		s.emitCompensation(ctx, &wtypes.CompensationInput{
			EventType:      wtypes.EventBudgetReleaseFailed,
			AggregateType:  "budget_reservation",
			AggregateID:    reservationID,
			IdempotencyKey: "release:" + reservationID,
			Payload: map[string]any{
				"reservation_id": reservationID,
				"error":          err.Error(),
			},
			TaskType: wtypes.TaskBudgetReleaseRetry,
			TaskPayload: handlerReleasePayload{
				ReservationID: reservationID,
			},
		})
	}
}

// recordUsage 写入 usage_ledger（best-effort）。
func (s *ChatService) recordUsage(ctx context.Context, tenantID string, rec *RequestRecord, rt *route, callID string,
	in, out, total, cached int, precision string) {
	if s.meter == nil || rec == nil || callID == "" || rt.modelID == "" || rt.providerID == "" {
		return
	}
	if tenantID == "" {
		tenantID = defaultTenantID
	}
	_, err := s.meter.Record(ctx, &costtypes.UsageInput{
		RequestID:      rec.ID,
		CallRecordID:   callID,
		TenantID:       tenantID,
		ModelID:        rt.modelID,
		ProviderID:     rt.providerID,
		InputTokens:    int64(in),
		OutputTokens:   int64(out),
		TotalTokens:    int64(total),
		CachedTokens:   int64(cached),
		TokenPrecision: precision,
	})
	if err != nil {
		slog.Warn("failed to record usage ledger, queuing compensation",
			"request_id", rec.RequestID, "call_record_id", callID, "error", err)
		s.emitCompensation(ctx, &wtypes.CompensationInput{
			TenantID:       tenantID,
			EventType:      wtypes.EventUsageRecordFailed,
			AggregateType:  "call_record",
			AggregateID:    callID,
			IdempotencyKey: "usage:" + callID,
			Payload: map[string]any{
				"request_id":     rec.ID,
				"call_record_id": callID,
				"error":          err.Error(),
			},
			TaskType: wtypes.TaskLedgerRecordRetry,
			TaskPayload: handlerRecordPayload{
				Usage: &costtypes.UsageInput{
					RequestID:      rec.ID,
					CallRecordID:   callID,
					TenantID:       tenantID,
					ModelID:        rt.modelID,
					ProviderID:     rt.providerID,
					InputTokens:    int64(in),
					OutputTokens:   int64(out),
					TotalTokens:    int64(total),
					CachedTokens:   int64(cached),
					TokenPrecision: precision,
				},
			},
		})
	}
}

// 补偿任务 payload 的本地镜像：避免 app 包依赖 worker/handler（循环依赖）。
// 字段必须与 handler.SettleRetryPayload / RecordRetryPayload / ReleaseRetryPayload 一致。
type handlerSettlePayload struct {
	ReservationID string  `json:"reservation_id"`
	ActualCost    float64 `json:"actual_cost"`
}
type handlerReleasePayload struct {
	ReservationID string `json:"reservation_id"`
}
type handlerRecordPayload struct {
	Usage *costtypes.UsageInput `json:"usage"`
}

// emitCompensation 写入补偿事件，失败只记日志（不影响已完成的用户响应）。
// 与 release 同理：调用方可能传入已取消的 ctx（SSE 断流），这里用无取消语义 +
// 独立超时，保证补偿事件在断流时也能落 Outbox，由 Worker 异步重试。
func (s *ChatService) emitCompensation(ctx context.Context, in *wtypes.CompensationInput) {
	if s.outbox == nil || in == nil {
		return
	}
	bgCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.outbox.Emit(bgCtx, in); err != nil {
		slog.Error("failed to emit compensation outbox event",
			"event_type", in.EventType, "idempotency_key", in.IdempotencyKey, "error", err)
	}
}

// estimateRequest 调用前估算输入/输出 Token。
func estimateRequest(req gwife.ChatRequest) (inputTokens, outputTokens int) {
	msgs := make([]tokenizer.Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, tokenizer.Message{Role: m.Role, Content: m.Content})
	}

	var extra strings.Builder
	for _, t := range req.Tools {
		extra.WriteString(t.Function.Name)
		extra.WriteString(t.Function.Description)
		if t.Function.Parameters != nil {
			if b, err := json.Marshal(t.Function.Parameters); err == nil {
				extra.Write(b)
			}
		}
	}

	inputTokens = tokenizer.EstimateChat(msgs, extra.String())
	outputTokens = defaultEstimateOutputTokens
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		outputTokens = *req.MaxTokens
	}
	return inputTokens, outputTokens
}

// effectiveUsage 决定最终计量值：Provider 未返回 Usage 时降级为估算并标记 ESTIMATED。
// emitStreamUsage 按 OpenAI stream_options.include_usage 约定，在流式末尾输出
// 独立 usage 帧。Choices 用空切片而非 nil，确保 JSON 为 "choices":[]；usage 数值
// 与记账口径（effectiveUsage 结果）一致，避免流内统计与账本对不上。
// 客户端已断开时不发送——handler 的 [DONE] 由 channel 关闭触发。
func buildStreamUsageFrame(req gwife.ChatRequest, id string, created int64,
	model string, in, out, total int) *gwife.ChatChunk {
	if req.StreamOptions == nil || !req.StreamOptions.IncludeUsage {
		return nil
	}
	return &gwife.ChatChunk{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: created,
		Model:   model,
		Choices: []gwife.ChunkChoice{},
		Usage: &gwife.Usage{
			PromptTokens:     in,
			CompletionTokens: out,
			TotalTokens:      total,
		},
	}
}

func emitStreamUsage(ctx context.Context, chunkCh chan<- *gwife.ChatChunk, req gwife.ChatRequest,
	id string, created int64, model string, in, out, total int) {
	chunk := buildStreamUsageFrame(req, id, created, model, in, out, total)
	if chunk == nil {
		return
	}
	select {
	case <-ctx.Done():
	case chunkCh <- chunk:
		collectCacheChunk(ctx, chunk)
	}
}

func effectiveUsage(req gwife.ChatRequest, content string, in, out, total int, precision string) (int, int, int, string) {
	if in == 0 && out == 0 && total == 0 {
		estInput, _ := estimateRequest(req)
		in = estInput
		out = tokenizer.EstimateText(content)
		total = in + out
		precision = costtypes.PrecisionEstimated
	}
	if total == 0 {
		total = in + out
	}
	if precision == "" {
		precision = costtypes.PrecisionProvider
	}
	return in, out, total, precision
}

// --- model routing ---

type route struct {
	providerID    string
	externalModel string
	modelID       string // model_registry UUID, empty on fallback routing
	reasoning     bool   // 模型声明 supports_reasoning，云适配器据此关闭思考
}

// resolve maps a public model ID to (provider_id, external_model_id).
//
// Resolution order:
//  1. model_registry lookup by registry UUID or external model ID
//  2. fallback: only one enabled provider registered → use it with the raw model ID
func (s *ChatService) resolve(ctx context.Context, model string) (*route, error) {
	if s.db != nil {
		query := `
			SELECT m.provider_id::text, m.external_model_id, m.id::text, m.capabilities
			FROM model_registry m
			JOIN provider_configs p ON p.id = m.provider_id
			WHERE (m.id::text = $1 OR m.external_model_id = $1)
			  AND m.enabled = true
			  AND m.status = 'active'
			  AND m.deleted_at IS NULL
			  AND p.enabled = true
			ORDER BY (m.external_model_id = $1) DESC
			LIMIT 1`

		var providerID, externalModel, modelID string
		var capsRaw []byte
		err := s.db.QueryRowContext(ctx, query, model).Scan(&providerID, &externalModel, &modelID, &capsRaw)
		switch {
		case err == nil:
			return &route{providerID: providerID, externalModel: externalModel,
				modelID: modelID, reasoning: routeReasoningFromCaps(capsRaw)}, nil
		case err != sql.ErrNoRows:
			return nil, fmt.Errorf("resolve model %q: %w", model, err)
		}
	}

	// Fallback for dev: single registered provider accepts the raw model ID.
	healthy, err := s.manager.ListHealthy(ctx)
	if err != nil {
		return nil, err
	}
	if len(healthy) != 1 {
		return nil, apperrors.New(apperrors.ErrModelNotFound,
			fmt.Sprintf("model %q is not registered and cannot be routed", model), nil)
	}
	slog.Warn("model not in registry, falling back to the only provider",
		"model", model, "provider_id", healthy[0])
	return &route{providerID: healthy[0], externalModel: model}, nil
}

// routeReasoningFromCaps 从 model_registry.capabilities JSONB 判断推理能力。
// 兼容规范标签（supports_reasoning）与历史短标签（reasoning/thinking）。
func routeReasoningFromCaps(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var caps []string
	if err := json.Unmarshal(raw, &caps); err != nil {
		return false
	}
	for _, c := range caps {
		if c == "supports_reasoning" || c == "reasoning" || c == "thinking" {
			return true
		}
	}
	return false
}

// --- conversions ---

func toProviderRequest(req gwife.ChatRequest, model string, stream bool, reasoning bool) providertypes.ProviderRequest {
	msgs := make([]providertypes.Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, providertypes.Message{Role: m.Role, Content: m.Content, Name: m.Name})
	}

	tools := make([]providertypes.Tool, 0, len(req.Tools))
	for _, t := range req.Tools {
		var pt providertypes.Tool
		pt.Type = t.Type
		pt.Function.Name = t.Function.Name
		pt.Function.Description = t.Function.Description
		pt.Function.Parameters = t.Function.Parameters
		tools = append(tools, pt)
	}

	var rf *providertypes.ResponseFormat
	if req.ResponseFormat != nil {
		rf = &providertypes.ResponseFormat{Type: req.ResponseFormat.Type, JSONSchema: req.ResponseFormat.JSONSchema}
	}

	return providertypes.ProviderRequest{
		Model:           model,
		Messages:        msgs,
		Temperature:     req.Temperature,
		TopP:            req.TopP,
		MaxTokens:       req.MaxTokens,
		DisableThinking: thinkingDisabledForBudget(req.MaxTokens),
		Reasoning:       reasoning,
		Stream:          stream,
		Tools:           tools,
		ToolChoice:      req.ToolChoice,
		ResponseFormat:  rf,
	}
}

func completionID(requestID string) string {
	if len(requestID) >= 8 {
		return "chatcmpl-" + requestID[:8]
	}
	if requestID == "" {
		return "chatcmpl-" + strings.Repeat("0", 8)
	}
	return "chatcmpl-" + requestID
}

// --- P08 质量引擎编排 ---

// evaluateOutput 调用质量引擎并 best-effort 落库；nil 表示引擎关闭或无落库上下文。
func (s *ChatService) evaluateOutput(ctx context.Context, req gwife.ChatRequest,
	rec *RequestRecord, rt *route, callID, content string) *qualityiface.QualityResult {
	if s.quality == nil {
		return nil
	}
	// rec/callID 为空（无 DB 记账）时仍评估，仅 quality_results 落库自动跳过
	ctx, span := s.startSpan(ctx, "quality.evaluate",
		tracing.Attr{Key: "request.id", Value: req.RequestID},
		tracing.Attr{Key: "call.id", Value: callID},
	)
	defer span.End()

	var recordID string
	if rec != nil {
		recordID = rec.ID
	}
	res, err := s.quality.Evaluate(ctx, buildQualityRequest(req, recordID, rt, callID, content))
	if err != nil {
		span.RecordError(err)
		slog.Warn("quality evaluation failed", "request_id", req.RequestID, "error", err)
		return nil
	}
	if res != nil {
		span.SetAttr("quality.score", strconv.FormatFloat(res.Score, 'f', 2, 64))
	}
	return res
}

// upgradeAttempt 在质量失败时执行一次升级尝试（TASK-P08-006，最多 1 次）。
// 升级调用本身失败或未通过评估时，交付升级尝试的输出并附警告；
// Provider 层面失败时回退交付原始输出。
func (s *ChatService) upgradeAttempt(ctx context.Context, req gwife.ChatRequest,
	rec *RequestRecord, plan *routeriface.RoutingPlan, failedIdx, prevAttempt int,
	estInput, estOutput int, parentCallID string, parentRT *route,
	parentResult *providertypes.ProviderResult, parentQ *qualityiface.QualityResult,
) (*gwife.ChatResponse, error) {

	baseWarnings := []string{
		fmt.Sprintf("routed to %s (%s, attempt %d)", parentRT.externalModel, plan.Complexity, prevAttempt),
		"quality " + string(parentQ.FailureCategory) +
			fmt.Sprintf(" (score %.0f) on %s — upgrading", parentQ.Score, parentRT.externalModel),
	}
	if w := promptRewriteWarning(req.Metadata); w != "" {
		baseWarnings = append(baseWarnings, w)
	}

	cand := plan.Candidates[failedIdx+1]
	rt2 := &route{providerID: cand.ProviderID, externalModel: cand.ExternalModel, modelID: cand.ModelID, reasoning: cand.Reasoning}

	reservationID, err := s.reserve(ctx, req.TenantID, rec, rt2, estInput, estOutput)
	if err != nil { // 升级预留失败：交付原始输出
		warnings := append(baseWarnings, "upgrade skipped: "+err.Error())
		in, out, total, _ := estimateUsageFallback(req, parentResult)
		return buildCompletion(req.RequestID, parentRT.externalModel, parentResult, in, out, total, warnings,
			thinkingDisabledForBudget(req.MaxTokens)), nil
	}

	attemptStart := time.Now()
	result2, callErr := s.manager.Execute(ctx, rt2.providerID,
		toProviderRequest(req, rt2.externalModel, false, rt2.reasoning))
	callID2 := s.recordCallAttempt(ctx, rec, rt2, result2, callErr, attemptStart,
		prevAttempt+1, plan.DecisionID, parentCallID, "upgrade")

	if callErr != nil { // 升级候选调用失败：交付原始输出
		s.release(ctx, reservationID)
		slog.Warn("quality upgrade attempt failed, delivering original output",
			"request_id", req.RequestID, "upgrade_model", rt2.externalModel, "error", callErr)
		warnings := append(baseWarnings, fmt.Sprintf("upgrade to %s failed: keep original output", rt2.externalModel))
		in, out, total, _ := estimateUsageFallback(req, parentResult)
		return buildCompletion(req.RequestID, parentRT.externalModel, parentResult, in, out, total, warnings,
			thinkingDisabledForBudget(req.MaxTokens)), nil
	}

	in, out, total, precision := effectiveUsage(req, result2.Content,
		result2.InputTokens, result2.OutputTokens, result2.TotalTokens, result2.TokenPrecision)
	s.recordUsage(ctx, req.TenantID, rec, rt2, callID2, in, out, total, result2.CachedTokens, precision)
	s.settle(ctx, reservationID, rt2, in, out)

	warnings := append(baseWarnings, fmt.Sprintf("upgraded to %s (attempt %d, quality retry)", rt2.externalModel, prevAttempt+1))
	if q2 := s.evaluateOutput(ctx, req, rec, rt2, callID2, result2.Content); q2 != nil && q2.UpgradeDecision != qtypes.DecisionContinue {
		warnings = append(warnings, qualityWarningMessage(q2))
		if !q2.Passed {
			warnings = append(warnings, "still below quality threshold after upgrade — delivering best available output")
		}
	}

	s.recorder.Finish(ctx, rec, "succeeded", "", "")
	slog.Info("quality upgrade completed",
		"request_id", req.RequestID,
		"from_model", parentRT.externalModel,
		"to_model", rt2.externalModel,
	)
	return buildCompletion(req.RequestID, rt2.externalModel, result2, in, out, total, warnings,
		thinkingDisabledForBudget(req.MaxTokens)), nil
}

// qualityWarningMessage 把质量结论压缩成一条用户可见警告。
func qualityWarningMessage(q *qualityiface.QualityResult) string {
	msg := fmt.Sprintf("quality %s (score %.0f)", string(q.FailureCategory), q.Score)
	if q.JudgeScore != nil && q.RuleScore != nil {
		msg += fmt.Sprintf(" [judge %.0f (%s) vs rule %.0f, %d tokens, cost %.4f]",
			*q.JudgeScore, q.JudgeResult, *q.RuleScore, q.JudgeTokens, q.JudgeCost)
	}
	if len(q.Details) > 0 {
		msg += ": " + q.Details[0]
		if len(q.Details) > 1 {
			msg += fmt.Sprintf(" (+%d more)", len(q.Details)-1)
		}
	}
	return msg
}

// estimateUsageFallback 在原始结果缺少 Usage 时给出降级计量（供升级失败回退交付）。
func estimateUsageFallback(req gwife.ChatRequest, result *providertypes.ProviderResult) (in, out, total int, precision string) {
	return effectiveUsage(req, result.Content,
		result.InputTokens, result.OutputTokens, result.TotalTokens, result.TokenPrecision)
}

// withThinkingHint 在小预算场景附加一条警告，说明思考阶段被主动关闭，
// 避免用户疑惑为何推理模型没有 reasoning 内容。
func withThinkingHint(warnings []string, thinkDisabled bool) []string {
	if thinkDisabled {
		warnings = append(warnings,
			"thinking disabled: max_tokens <= "+itoa(reasoningThinkFloor)+" (budget floor for reasoning models)")
	}
	return warnings
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func buildCompletion(requestID, model string, result *providertypes.ProviderResult,
	in, out, total int, warnings []string, thinkDisabled bool) *gwife.ChatResponse {
	warnings = withThinkingHint(warnings, thinkDisabled)

	return &gwife.ChatResponse{
		ID:      completionID(requestID),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   model,
		Choices: []gwife.Choice{
			{
				Index:        0,
				Message:      gwife.Message{Role: "assistant", Content: result.Content},
				FinishReason: result.FinishReason,
			},
		},
		Usage:    gwife.Usage{PromptTokens: in, CompletionTokens: out, TotalTokens: total},
		Warnings: warnings,
	}
}

// buildQualityRequest 组装质量评估请求：response_format 与 metadata hints 在此解析。
func buildQualityRequest(req gwife.ChatRequest, recordID string, rt *route, callID, content string) qualityiface.QualityRequest {
	var sb strings.Builder
	for _, m := range req.Messages {
		sb.WriteString(m.Role)
		sb.WriteString(": ")
		sb.WriteString(m.Content)
		sb.WriteByte('\n')
	}

	q := qualityiface.QualityRequest{
		RequestID:       req.RequestID,
		RequestRecordID: recordID,
		CallRecordID:    callID,
		TenantID:        req.TenantID,
		ModelID:         rt.modelID,
		OriginalPrompt:  truncateRunes(sb.String(), 4000),
		ModelOutput:     content,
	}
	if rf := req.ResponseFormat; rf != nil {
		switch rf.Type {
		case "json_object":
			q.OutputFormat = "json"
		case "json_schema":
			q.OutputFormat = "json"
			// OpenAI 规范：json_schema 是 {name, schema, strict} 包装；取内层 schema
			if inner, ok := rf.JSONSchema["schema"].(map[string]any); ok && len(rf.JSONSchema) <= 3 {
				q.JSONSchema = inner
			} else {
				q.JSONSchema = rf.JSONSchema
			}
		}
	}
	applyMetadataHints(req.Metadata, &q)
	return q
}

// applyMetadataHints 解析 metadata.modelflow_quality：
// {"required_keywords": [], "required_sections": [], "code_language": "go", "output_format": "json", "judge": false,
//
//	"task_type": "code_generation", "complexity": "complex", "dimension_weights": {"semantic_correctness": 0.5},
//	"sandbox": false}
func applyMetadataHints(md map[string]any, q *qualityiface.QualityRequest) {
	hints, ok := md["modelflow_quality"].(map[string]any)
	if !ok {
		return
	}
	q.RequiredKeywords = stringList(hints["required_keywords"])
	q.RequiredSections = stringList(hints["required_sections"])
	if s, ok := hints["code_language"].(string); ok && s != "" {
		q.CodeLanguage = s
	}
	if s, ok := hints["output_format"].(string); ok && q.OutputFormat == "" {
		q.OutputFormat = s
	}
	if _, ok := hints["json_schema"]; ok && q.JSONSchema == nil {
		if m, ok := hints["json_schema"].(map[string]any); ok {
			q.JSONSchema = m
		}
	}
	// judge=false 允许单次请求关闭 LLM Judge，控制低风险请求成本。
	if b, ok := hints["judge"].(bool); ok && !b {
		q.DisableJudge = true
	}
	// sandbox=false 允许单次请求跳过 Docker 沙箱（默认由 Feature.CodeSandbox 控制）。
	if b, ok := hints["sandbox"].(bool); ok && !b {
		q.DisableSandbox = true
	}
	// P1-3：任务类型/复杂度决定六维权重；dimension_weights 为单次覆盖（仍受归一化与白名单校验）。
	if s, ok := hints["task_type"].(string); ok {
		q.TaskType = s
	}
	if s, ok := hints["complexity"].(string); ok {
		q.Complexity = s
	}
	if m, ok := hints["dimension_weights"].(map[string]any); ok {
		q.DimensionWeights = floatWeightMap(m)
	}
}

func floatWeightMap(in map[string]any) map[string]float64 {
	out := make(map[string]float64, len(in))
	for k, v := range in {
		switch x := v.(type) {
		case float64:
			out[k] = x
		case int:
			out[k] = float64(x)
		}
	}
	return out
}

func stringList(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, el := range arr {
		if s, ok := el.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
