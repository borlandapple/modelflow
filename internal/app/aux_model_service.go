// Package app 实现 Application 层：连接 Gateway、Provider 与 Prompt 模块。
//
// aux_model_service.go 实现 Prompt 模块定义的两个外部模型端口：
//   - context.Summarizer：上下文压缩的 LLM 摘要
//   - ifaces.OptimizationModelExecutor：智能 Prompt 优化
//
// 约束：
//   - 不调用业务 Tool，只做纯文本补全；
//   - Temperature ≤ 0.2；
//   - 调用产生的 Token/费用 best-effort 写入 call_records + usage_ledger，
//     关联同一个业务 request_id（独立 call_record），失败不影响主流程。
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	costiface "github.com/modelflow/modelflow/internal/cost/interface"
	costtypes "github.com/modelflow/modelflow/internal/cost/types"
	"github.com/modelflow/modelflow/internal/database"
	ctxengine "github.com/modelflow/modelflow/internal/prompt/context"
	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
	providertypes "github.com/modelflow/modelflow/internal/provider/types"
	"github.com/modelflow/modelflow/pkg/tokenizer"
)

const (
	// auxDefaultTemperature 是辅助模型调用的默认温度（越低越稳定）。
	auxDefaultTemperature = 0.1
	// auxCallType 复用 call_records 的 primary 类型（表约束仅允许 primary/upgrade/retry）。
	auxCallType = "primary"
)

// auxProviderManager 是 AuxModelService 依赖的 Provider 能力子集。
type auxProviderManager interface {
	Execute(ctx context.Context, providerID string, req providertypes.ProviderRequest) (*providertypes.ProviderResult, error)
	ListHealthy(ctx context.Context) ([]string, error)
}

// AuxModelService 用真实 Provider 实现摘要与智能优化端口。
type AuxModelService struct {
	db        *database.DB
	providers auxProviderManager
	meter     costiface.CostMeter
	recorder  *RequestRecorder
}

// NewAuxModelService 创建辅助模型服务；meter 允许为 nil（关闭费用计量）。
func NewAuxModelService(db *database.DB, providers auxProviderManager, meter costiface.CostMeter) *AuxModelService {
	return &AuxModelService{
		db:        db,
		providers: providers,
		meter:     meter,
		recorder:  NewRequestRecorder(db),
	}
}

// auxRoute 是一次辅助调用的目标 Provider/模型。
type auxRoute struct {
	providerID    string
	externalModel string
	modelID       string // model_registry UUID；路由到注册表外时为空
}

// auxCall 是一次辅助模型调用的输入。
type auxCall struct {
	RequestID string
	TenantID  string
	ModelHint string
	Purpose   string
	// PreferLocal 要求优先选本地 Provider（ollama）的模型。
	PreferLocal bool

	SystemPrompt string
	UserPrompt   string
	MaxTokens    int
	Temperature  float64
}

// auxCallResult 是一次辅助模型调用的计量结果。
type auxCallResult struct {
	content      string
	inputTokens  int
	outputTokens int
	totalTokens  int
	precision    string
	cost         float64
	latencyMs    int64
	route        *auxRoute
	callID       string
}

// Summarize 实现 context.Summarizer。
func (s *AuxModelService) Summarize(ctx context.Context, req ctxengine.SummarizeRequest) (*ctxengine.SummarizeResult, error) {
	if s == nil || s.providers == nil {
		return nil, errors.New("aux model service unavailable")
	}
	systemPrompt, userPrompt := ctxengine.BuildSummarizePrompt(req)
	res, err := s.call(ctx, auxCall{
		RequestID:    req.RequestID,
		TenantID:     req.TenantID,
		ModelHint:    req.ModelHint,
		Purpose:      "summary",
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    int(req.TargetTokens),
		Temperature:  auxDefaultTemperature,
	})
	if err != nil {
		return nil, err
	}
	return &ctxengine.SummarizeResult{
		Summary:      ctxengine.ParseSummaryContent(res.content),
		InputTokens:  int64(res.inputTokens),
		OutputTokens: int64(res.outputTokens),
		Cost:         res.cost,
		Model:        res.route.externalModel,
		LatencyMs:    res.latencyMs,
	}, nil
}

// ExecuteOptimization 实现 ifaces.OptimizationModelExecutor。
func (s *AuxModelService) ExecuteOptimization(ctx context.Context, params promptiface.OptimizationParams) (*promptiface.OptimizationResult, error) {
	if s == nil || s.providers == nil {
		return nil, errors.New("aux model service unavailable")
	}
	temp := params.Temperature
	if temp <= 0 {
		temp = auxDefaultTemperature
	}
	res, err := s.call(ctx, auxCall{
		RequestID:    params.RequestID,
		TenantID:     params.TenantID,
		ModelHint:    params.ModelHint,
		Purpose:      "optimization",
		SystemPrompt: params.SystemPrompt,
		UserPrompt:   params.UserPrompt,
		MaxTokens:    params.MaxTokens,
		Temperature:  temp,
		PreferLocal:  params.PreferLocal,
	})
	if err != nil {
		return nil, err
	}
	return &promptiface.OptimizationResult{
		Content:         res.content,
		InputTokens:     res.inputTokens,
		OutputTokens:    res.outputTokens,
		TotalTokens:     res.totalTokens,
		Cost:            res.cost,
		ProviderCallID:  res.callID,
		ProviderID:      res.route.providerID,
		ModelID:         res.route.modelID,
		ExternalModelID: res.route.externalModel,
		LatencyMs:       res.latencyMs,
	}, nil
}

// call 执行一次纯文本模型调用，并完成用量计量与记账。
func (s *AuxModelService) call(ctx context.Context, in auxCall) (*auxCallResult, error) {
	route, err := s.resolveRoute(ctx, in.ModelHint, in.PreferLocal)
	if err != nil {
		return nil, err
	}

	maxTokens := in.MaxTokens
	temp := in.Temperature
	req := providertypes.ProviderRequest{
		Model: route.externalModel,
		Messages: []providertypes.Message{
			{Role: "system", Content: in.SystemPrompt},
			{Role: "user", Content: in.UserPrompt},
		},
		Stream: false,
		// 本地辅助改写不需要 <think> 阶段：推理模型默认会先输出大量思考 token，
		// 既吃满 max_tokens 又把 1 秒的任务拖到 60 秒以上。PreferLocal 调用显式关闭。
		DisableThinking: in.PreferLocal,
	}
	if temp > 0 {
		req.Temperature = &temp
	}
	if maxTokens > 0 {
		req.MaxTokens = &maxTokens
	}

	startedAt := time.Now()
	result, err := s.providers.Execute(ctx, route.providerID, req)
	latencyMs := time.Since(startedAt).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("aux %s call provider %s: %w", in.Purpose, route.providerID, err)
	}
	if result == nil {
		return nil, fmt.Errorf("aux %s call provider %s returned empty result", in.Purpose, route.providerID)
	}
	if result.LatencyMs > 0 {
		latencyMs = result.LatencyMs
	}

	inputTokens, outputTokens, totalTokens, precision := auxUsage(in, result)
	cost := s.predictCost(ctx, route.modelID, inputTokens, outputTokens)
	// P1-7：只有 optimization 用途的辅助调用费用计入 usage_ledger.optimization_cost，
	// judge/摘要等其余辅助调用保持 0，避免净收益口径重复扣减。
	optimizationCost := 0.0
	if in.Purpose == "optimization" {
		optimizationCost = cost
	}
	callID := s.recordUsage(ctx, in.RequestID, in.TenantID, route,
		inputTokens, outputTokens, totalTokens, result.CachedTokens, precision, latencyMs, startedAt, optimizationCost)

	slog.Info("aux model call completed",
		"purpose", in.Purpose,
		"request_id", in.RequestID,
		"provider_id", route.providerID,
		"model", route.externalModel,
		"input_tokens", inputTokens,
		"output_tokens", outputTokens,
		"token_precision", precision,
		"latency_ms", latencyMs,
	)

	return &auxCallResult{
		content:      result.Content,
		inputTokens:  inputTokens,
		outputTokens: outputTokens,
		totalTokens:  totalTokens,
		precision:    precision,
		cost:         cost,
		latencyMs:    latencyMs,
		route:        route,
		callID:       callID,
	}, nil
}

// resolveRoute 解析辅助调用目标：优先 ModelHint，其次注册表中健康 Provider 的模型。
// preferLocal=true 时严格限定本地 Provider（ollama）：没有本地模型就返回错误，
// 避免"本地 AI 改写"意外路由到云模型产生费用（调用方会降级原文）。
func (s *AuxModelService) resolveRoute(ctx context.Context, modelHint string, preferLocal bool) (*auxRoute, error) {
	if s.db != nil {
		const base = `
			SELECT m.provider_id::text, m.external_model_id, m.id::text
			FROM model_registry m
			JOIN provider_configs p ON p.id = m.provider_id
			WHERE m.enabled = true AND m.status = 'active' AND m.deleted_at IS NULL AND p.enabled = true`
		localOnly := ""
		if preferLocal {
			localOnly = " AND p.provider_type = 'ollama'"
		}

		var row *sql.Row
		if modelHint != "" {
			row = s.db.QueryRowContext(ctx, base+localOnly+`
				AND (m.id::text = $1 OR m.external_model_id = $1)
				ORDER BY (m.external_model_id = $1) DESC
				LIMIT 1`, modelHint)
		} else {
			row = s.db.QueryRowContext(ctx, base+localOnly+`
				ORDER BY (p.health_status = 'healthy') DESC, m.external_model_id ASC
				LIMIT 1`)
		}

		var route auxRoute
		err := row.Scan(&route.providerID, &route.externalModel, &route.modelID)
		switch {
		case err == nil:
			return &route, nil
		case err != sql.ErrNoRows:
			return nil, fmt.Errorf("resolve aux model %q: %w", modelHint, err)
		}
	}

	// preferLocal 不允许注册表外兜底：无法确认该 Provider 是否为本地，
	// 宁可改写失败降级原文，也不把辅助调用送去云模型。
	if preferLocal {
		return nil, fmt.Errorf("no registered local model for auxiliary call (hint %q)", modelHint)
	}

	// 注册表外兜底：ModelHint 作为上游模型名，要求恰好一个健康 Provider。
	if modelHint == "" {
		return nil, errors.New("no active model registered for auxiliary call")
	}
	healthy, err := s.providers.ListHealthy(ctx)
	if err != nil {
		return nil, fmt.Errorf("list healthy providers: %w", err)
	}
	if len(healthy) != 1 {
		return nil, fmt.Errorf("aux model %q is not registered and %d healthy providers available", modelHint, len(healthy))
	}
	slog.Warn("aux model not in registry, falling back to the only healthy provider",
		"model", modelHint, "provider_id", healthy[0])
	return &auxRoute{providerID: healthy[0], externalModel: modelHint}, nil
}

// auxUsage 归一化用量：Provider 未返回 Usage 时按文本估算并标记 ESTIMATED。
func auxUsage(in auxCall, result *providertypes.ProviderResult) (input, output, total int, precision string) {
	input = result.InputTokens
	output = result.OutputTokens
	total = result.TotalTokens
	if input == 0 && output == 0 && total == 0 {
		input = tokenizer.EstimateText(in.SystemPrompt) + tokenizer.EstimateText(in.UserPrompt)
		output = tokenizer.EstimateText(result.Content)
		total = input + output
		precision = costtypes.PrecisionEstimated
		return input, output, total, precision
	}
	if total == 0 {
		total = input + output
	}
	precision = result.TokenPrecision
	if precision == "" {
		precision = costtypes.PrecisionProvider
	}
	return input, output, total, precision
}

// predictCost 预估本次调用费用；未配置价格时返回 0。
func (s *AuxModelService) predictCost(ctx context.Context, modelID string, input, output int) float64 {
	if s.meter == nil || modelID == "" {
		return 0
	}
	pred, err := s.meter.Predict(ctx, modelID, input, output)
	if err != nil {
		slog.Warn("aux call cost prediction failed", "model_id", modelID, "error", err)
		return 0
	}
	return pred.TotalCost
}

// recordUsage best-effort 写入 call_records 与 usage_ledger，返回 call_record ID。
func (s *AuxModelService) recordUsage(ctx context.Context, requestID, tenantID string, route *auxRoute,
	input, output, total, cached int, precision string, latencyMs int64, startedAt time.Time, optimizationCost float64) string {
	if s.db == nil || requestID == "" || route == nil || route.modelID == "" || route.providerID == "" {
		return ""
	}
	if tenantID == "" {
		tenantID = defaultTenantID
	}

	recordID, err := s.ensureRequestRecord(ctx, tenantID, requestID)
	if err != nil {
		slog.Warn("failed to ensure request record for aux call", "request_id", requestID, "error", err)
		return ""
	}
	callID := s.recorder.RecordCall(ctx, CallRecordInput{
		RequestRecordID: recordID,
		ProviderID:      route.providerID,
		ModelID:         route.modelID,
		CallType:        auxCallType,
		Status:          "succeeded",
		InputTokens:     input,
		OutputTokens:    output,
		TotalTokens:     total,
		LatencyMs:       latencyMs,
		StartedAt:       startedAt,
	})
	if callID == "" || s.meter == nil {
		return callID
	}
	if _, err := s.meter.Record(ctx, &costtypes.UsageInput{
		RequestID:        recordID,
		CallRecordID:     callID,
		TenantID:         tenantID,
		ModelID:          route.modelID,
		ProviderID:       route.providerID,
		InputTokens:      int64(input),
		OutputTokens:     int64(output),
		TotalTokens:      int64(total),
		CachedTokens:     int64(cached),
		TokenPrecision:   precision,
		OptimizationCost: optimizationCost,
	}); err != nil {
		slog.Warn("failed to record aux usage ledger", "request_id", requestID, "error", err)
	}
	return callID
}

// ensureRequestRecord 复用已存在的请求记录，不存在时创建（与 Prompt 仓储口径一致）。
func (s *AuxModelService) ensureRequestRecord(ctx context.Context, tenantID, requestID string) (string, error) {
	const query = `
		INSERT INTO request_records (tenant_id, request_id, status, started_at, completed_at)
		VALUES ($1, $2, 'succeeded', NOW(), NOW())
		ON CONFLICT (request_id) DO UPDATE SET status = request_records.status
		RETURNING id::text`

	var id string
	if err := s.db.QueryRowContext(ctx, query, tenantID, requestID).Scan(&id); err != nil {
		return "", fmt.Errorf("ensure request record: %w", err)
	}
	return id, nil
}
