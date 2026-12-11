// Package service 编排 Prompt 结构分析、规则优化、验证与快照持久化。
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/modelflow/modelflow/internal/prompt/analyzer"
	"github.com/modelflow/modelflow/internal/prompt/evaluator"
	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
	"github.com/modelflow/modelflow/internal/prompt/optimizer"
	"github.com/modelflow/modelflow/internal/prompt/types"
	"github.com/modelflow/modelflow/internal/prompt/validator"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
	"github.com/modelflow/modelflow/pkg/tokenizer"
)

// RecordStore 是优化记录持久化接口（由 repository 实现）。
type RecordStore interface {
	Save(ctx context.Context, in types.RecordInput) (*types.Record, error)
	GetByID(ctx context.Context, id string) (*types.RecordDetail, error)
	List(ctx context.Context, limit, offset int) ([]*types.Record, error)
}

// RuleConfigStore 加载与保存规则配置（由 repository 实现，tenant 隔离）。
type RuleConfigStore interface {
	Load(ctx context.Context, tenantID string) (types.RuleConfig, error)
	Save(ctx context.Context, tenantID string, cfg types.RuleConfig) (types.RuleConfig, error)
}

// PromptEngine 是 Prompt 规则优化 + 可选智能优化的主流程编排器。
//
// Phase 04 全程不调用任何 Provider，纯规则处理。
// Phase 05 可选调用 OptimizationModelExecutor 端口触发 LLM 改写。
// executor 为 nil 时智能优化自动跳过，不影响规则优化结果。
type PromptEngine struct {
	records  RecordStore
	rules    RuleConfigStore
	executor promptiface.OptimizationModelExecutor
	// benefitPricer 由装配层注入：返回目标模型每 1K 输入 Token 的单价（P1-7）。
	// 签名 (ctx, modelID) → (inputPricePer1K, error)；nil 时按 unpriced 处理。
	benefitPricer func(ctx context.Context, modelID string) (float64, error)
	// intelligentGloballyDisabled 由装配层按 MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER 注入。
	// true 时无视租户规则与请求级开关，强制跳过 LLM 智能改写（FAQ 承诺的全局关闭语义）。
	// 零值 false 保持既有行为，兼容单测与独立使用。
	intelligentGloballyDisabled bool
}

// NewPromptEngine 创建 Prompt 引擎；records / rules / executor 均允许为 nil（便于测试与降级）。
func NewPromptEngine(records RecordStore, rules RuleConfigStore, executor promptiface.OptimizationModelExecutor) *PromptEngine {
	return &PromptEngine{records: records, rules: rules, executor: executor}
}

// SetIntelligentOptimizerEnabled 由装配层注入全局智能优化开关。
// enabled=false 时所有租户/请求的 LLM 智能改写均被强制关闭；默认（未调用）视为开启。
func (e *PromptEngine) SetIntelligentOptimizerEnabled(enabled bool) {
	e.intelligentGloballyDisabled = !enabled
}

// SetBenefitPricer 注入 P1-7 净收益所需的输入单价查询函数。
// 装配层用 CostMeter.Predict(ctx, modelID, 1000, 0).InputCost 包装即可。
func (e *PromptEngine) SetBenefitPricer(fn func(ctx context.Context, modelID string) (float64, error)) {
	e.benefitPricer = fn
}

// Optimize 执行规则优化。
func (e *PromptEngine) Optimize(ctx context.Context, req *types.PromptRequest) (*types.OptimizedPrompt, error) {
	if req == nil {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "prompt request is required", nil)
	}

	started := time.Now()
	cfg := e.loadConfig(ctx, req.TenantID)
	applyOptions(&cfg, req.Options)
	// 全局开关优先于租户规则与请求级 IntelligentOptimize，兑现
	// MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER=false 可关闭智能改写的承诺。
	if e.intelligentGloballyDisabled {
		cfg.IntelligentOptimize = false
	}

	req = cloneRequest(req)
	if req.RequestID == "" {
		req.RequestID = "opt-" + randomHex(12)
	}

	result := &types.OptimizedPrompt{
		RequestID:         req.RequestID,
		RuleVersion:       cfg.Version,
		Status:            types.StatusSkipped,
		OriginalMessages:  types.CloneMessages(req.Messages),
		OptimizedMessages: types.CloneMessages(req.Messages),
	}

	origTokens := estimateTokens(req.Messages, req.Tools)
	origChars := totalRunes(req.Messages)
	result.Stats = types.OptimizationStats{
		OriginalTokens:  origTokens,
		OptimizedTokens: origTokens,
		OriginalChars:   origChars,
		OptimizedChars:  origChars,
		ToolCount:       len(req.Tools),
	}

	if len(req.Messages) == 0 {
		result.Warnings = append(result.Warnings, "Prompt 为空，跳过优化")
		result.DurationMs = time.Since(started).Milliseconds()
		return result, nil
	}

	structure := analyzer.NewStructureAnalyzer(analyzer.NewDetector(cfg.ProtectedKeywords))
	analyzed := structure.Analyze(req, cfg)
	result.Warnings = append(result.Warnings, analyzed.Warnings...)
	result.Stats.ProtectedFragments = analyzed.Stats.ProtectedFragments

	working := buildWorkingMessages(req, analyzed, cfg)
	compressor := optimizer.NewCompressor(cfg)
	compressed := compressor.Run(working, optimizer.Flags{
		Whitespace:      !req.Options.DisableWhitespace && cfg.RuleEnabled(types.RuleWhitespace),
		Deduplicate:     !req.Options.DisableDeduplicate && cfg.RuleEnabled(types.RuleDeduplicate),
		SystemTrim:      cfg.OptimizeSystem && cfg.RuleEnabled(types.RuleSystemTrim),
		HistoryCompress: cfg.CompressHistory && cfg.RuleEnabled(types.RuleHistoryCompress),
	})

	optimized, fragments, restoreWarnings := restoreMessages(req.Messages, compressed.Messages)
	result.Fragments = fragments
	result.Changes = compressed.Changes
	result.AppliedRules = compressed.AppliedRules
	result.Warnings = append(result.Warnings, compressed.Warnings...)
	result.Warnings = append(result.Warnings, restoreWarnings...)

	optTokens := estimateTokens(optimized, req.Tools)
	result.Stats.OptimizedTokens = optTokens
	result.Stats.OptimizedChars = totalRunes(optimized)
	result.Stats.TokensSaved = origTokens - optTokens
	result.Stats.CompressedMessages = compressed.CompressedMessages
	if origTokens > 0 {
		result.Stats.SavingsRatio = float64(result.Stats.TokensSaved) / float64(origTokens)
	}

	validation := validator.New(cfg).Validate(validator.Input{
		Original:        req.Messages,
		Optimized:       optimized,
		Fragments:       fragments,
		OriginalTools:   req.Tools,
		OptimizedTools:  req.Tools,
		OriginalTokens:  origTokens,
		OptimizedTokens: optTokens,
	})
	result.Validation = *validation

	switch {
	case len(restoreWarnings) > 0:
		rollback(result, "保护片段恢复失败："+strings.Join(restoreWarnings, "；"))
	case !validation.Passed:
		rollback(result, "验证失败："+strings.Join(validation.Errors, "；"))
	case compressed.CompressedMessages == 0:
		result.OptimizedMessages = types.CloneMessages(req.Messages)
		result.Warnings = append(result.Warnings, "未产生可压减内容")
	case result.Stats.TokensSaved < int64(cfg.MinSavingsTokens):
		result.OptimizedMessages = types.CloneMessages(req.Messages)
		result.Warnings = append(result.Warnings,
			fmt.Sprintf("节省 Token %d 未达到阈值 %d", result.Stats.TokensSaved, cfg.MinSavingsTokens))
	default:
		result.OptimizedMessages = optimized
		result.Status = types.StatusSucceeded
	}

	// Phase 05：在规则优化成功的基础上可选触发智能优化。
	intelStats := types.IntelligentOptimizationStats{Skipped: true, SkippedReason: "rule_not_succeeded"}
	if result.Status == types.StatusSucceeded {
		// 全局开关优先级最高：即使请求级显式要求智能优化，也不能反转
		// MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER=false 的全局关闭。
		if req.Options.IntelligentOptimize && !e.intelligentGloballyDisabled {
			cfg.IntelligentOptimize = true
		}
		if req.Options.IntelligentMode != "" {
			cfg.IntelligentMode = req.Options.IntelligentMode
		}
		intelOut := optimizer.NewIntelligentOptimizer(cfg, e.executor).
			Optimize(ctx, req.RequestID, req.TenantID, req.Messages, result.OptimizedMessages, result.Fragments, origTokens)
		intelStats = intelOut.Stats
		if len(intelOut.Warnings) > 0 {
			result.Warnings = append(result.Warnings, intelOut.Warnings...)
		}
		if intelOut.Stats.Status == "succeeded" {
			result.OptimizedMessages = intelOut.OptimizedMessages
			// 更新计量：智能优化后 Token 可能进一步降低。
			newOptTokens := estimateTokens(result.OptimizedMessages, req.Tools)
			result.Stats.OptimizedTokens = newOptTokens
			result.Stats.OptimizedChars = totalRunes(result.OptimizedMessages)
			result.Stats.TokensSaved = origTokens - newOptTokens
			if origTokens > 0 {
				result.Stats.SavingsRatio = float64(result.Stats.TokensSaved) / float64(origTokens)
			}
			// 再次验证（复用 validator，确保 Protected 片段仍完整）。
			intelValidation := validator.New(cfg).Validate(validator.Input{
				Original:        req.Messages,
				Optimized:       result.OptimizedMessages,
				Fragments:       result.Fragments,
				OriginalTools:   req.Tools,
				OptimizedTools:  req.Tools,
				OriginalTokens:  origTokens,
				OptimizedTokens: newOptTokens,
			})
			result.Validation = *intelValidation
			if !intelValidation.Passed {
				rollback(result, "智能优化后验证失败："+strings.Join(intelValidation.Errors, "；"))
			}
		}
	}
	result.IntelligentStats = intelStats

	// P1-7：净收益三元组。输入单价缺失时 evaluator 按 unpriced 降级，三数字段仍返回。
	inputPrice := 0.0
	if e.benefitPricer != nil && req.ModelID != "" {
		if p, err := e.benefitPricer(ctx, req.ModelID); err == nil && p > 0 {
			inputPrice = p
		} else if err != nil {
			slog.Warn("benefit price lookup failed, reporting unpriced", "model_id", req.ModelID, "error", err)
		}
	}
	benefit := evaluator.ComputeBenefit(result.Stats.TokensSaved, inputPrice, intelStats.Cost)
	result.Stats.GrossSaving = benefit.GrossSaving
	result.Stats.OptimizationCost = benefit.OptimizationCost
	result.Stats.NetSaving = benefit.NetSaving
	result.Stats.Currency = benefit.Currency
	result.Stats.PriceSource = benefit.PriceSource

	result.DurationMs = time.Since(started).Milliseconds()
	e.persist(ctx, req, result)

	return result, nil
}

// Validate 对已有的优化结果单独执行验证（管理/测试用途）。
//
// targets 可选；传入时执行适配后校验（Token 窗口、目标模型字段）。
func (e *PromptEngine) Validate(ctx context.Context, optimized *types.OptimizedPrompt, original *types.PromptRequest, targets ...validator.Target) (*types.ValidationResult, error) {
	if optimized == nil || original == nil {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "optimized prompt and original request are required", nil)
	}

	target := validator.Target{}
	if len(targets) > 0 {
		target = targets[0]
	}

	cfg := e.loadConfig(ctx, original.TenantID)
	applyOptions(&cfg, original.Options)

	fragments := optimized.Fragments
	if len(fragments) == 0 {
		structure := analyzer.NewStructureAnalyzer(analyzer.NewDetector(cfg.ProtectedKeywords))
		analyzed := structure.Analyze(original, cfg)
		for _, m := range analyzed.Messages {
			fragments = append(fragments, m.Fragments...)
		}
	}

	origTokens := estimateTokens(original.Messages, original.Tools)
	optTokens := estimateTokens(optimized.OptimizedMessages, original.Tools)

	return validator.New(cfg).Validate(validator.Input{
		Original:        original.Messages,
		Optimized:       optimized.OptimizedMessages,
		Fragments:       fragments,
		OriginalTools:   original.Tools,
		OptimizedTools:  original.Tools,
		OriginalTokens:  origTokens,
		OptimizedTokens: optTokens,
		Target:          target,
	}), nil
}

// GetOptimization 查询优化记录与快照（request_id → optimization_id → 原始 + 优化版本）。
func (e *PromptEngine) GetOptimization(ctx context.Context, id string) (*types.RecordDetail, error) {
	if e.records == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "optimization record not found", nil)
	}
	return e.records.GetByID(ctx, id)
}

// ListOptimizations 分页返回优化运行概要（P09 优化记录列表页）。
func (e *PromptEngine) ListOptimizations(ctx context.Context, limit, offset int) ([]*types.Record, error) {
	if e.records == nil {
		return nil, nil
	}
	return e.records.List(ctx, limit, offset)
}

// RuleConfig 返回当前生效的规则配置（tenant 隔离）。
func (e *PromptEngine) RuleConfig(ctx context.Context, tenantID string) types.RuleConfig {
	return e.loadConfig(ctx, tenantID)
}

// SaveRules 持久化规则配置（tenant 隔离）。写入前做字段校验并自动生成版本。
func (e *PromptEngine) SaveRules(ctx context.Context, tenantID string, cfg types.RuleConfig) (types.RuleConfig, error) {
	if e.rules == nil {
		return cfg, errors.New("rule store unavailable")
	}
	if err := types.ValidateRuleConfig(cfg); err != nil {
		return cfg, apperrors.New(apperrors.ErrInvalidParam, err.Error(), err)
	}
	if cfg.Version == "" {
		cfg.Version = fmt.Sprintf("rule-v-%d", time.Now().UnixMilli())
	}
	saved, err := e.rules.Save(ctx, tenantID, cfg)
	if err != nil {
		return cfg, fmt.Errorf("save prompt rules: %w", err)
	}
	return saved, nil
}

func (e *PromptEngine) loadConfig(ctx context.Context, tenantID string) types.RuleConfig {
	if e.rules == nil {
		return types.DefaultRuleConfig()
	}
	cfg, err := e.rules.Load(ctx, tenantID)
	if err != nil {
		slog.Warn("failed to load prompt rule config, using defaults", "error", err)
		return types.DefaultRuleConfig()
	}
	return cfg.WithDefaults()
}

func (e *PromptEngine) persist(ctx context.Context, req *types.PromptRequest, result *types.OptimizedPrompt) {
	if e.records == nil {
		return
	}
	if result.Status != types.StatusSucceeded && result.Status != types.StatusRolledBack {
		return
	}

	originalSnapshot, err := json.Marshal(result.OriginalMessages)
	if err != nil {
		slog.Warn("failed to marshal original prompt snapshot", "error", err)
		return
	}
	optimizedSnapshot, err := json.Marshal(result.OptimizedMessages)
	if err != nil {
		slog.Warn("failed to marshal optimized prompt snapshot", "error", err)
		return
	}

	validationStatus := "failed"
	if result.Validation.Passed {
		validationStatus = "passed"
	}

	rec, err := e.records.Save(ctx, types.RecordInput{
		RequestID:         req.RequestID,
		TenantID:          req.TenantID,
		ModelID:           req.ModelID,
		RuleVersion:       result.RuleVersion,
		Status:            result.Status,
		ValidationStatus:  validationStatus,
		RollbackReason:    result.RollbackReason,
		OriginalTokens:    result.Stats.OriginalTokens,
		OptimizedTokens:   result.Stats.OptimizedTokens,
		OptimizationCost:  result.Stats.OptimizationCost,
		DurationMs:        result.DurationMs,
		OriginalSnapshot:  string(originalSnapshot),
		OptimizedSnapshot: string(optimizedSnapshot),
		Metadata: map[string]any{
			"applied_rules":              result.AppliedRules,
			"changes":                    result.Changes,
			"validation":                 result.Validation,
			"warnings":                   result.Warnings,
			"protected_fragments":        len(result.Fragments),
			"compressed_messages":        result.Stats.CompressedMessages,
			"tokens_saved":               result.Stats.TokensSaved,
			"attempted_optimized_tokens": result.Stats.OptimizedTokens,
			// P1-7：三元组快照，记录详情可回放收益计算（口径见 docs/05-prompt/09）。
			"benefit": map[string]any{
				"gross_saving":      result.Stats.GrossSaving,
				"optimization_cost": result.Stats.OptimizationCost,
				"net_saving":        result.Stats.NetSaving,
				"currency":          result.Stats.Currency,
				"price_source":      result.Stats.PriceSource,
			},
		},
	})
	if err != nil {
		slog.Warn("failed to persist prompt optimization record",
			"request_id", req.RequestID, "error", err)
		result.Warnings = append(result.Warnings, "优化记录持久化失败："+err.Error())
		return
	}
	result.OptimizationID = rec.ID
}

// rollback 将结果标记为回滚并恢复原始 Prompt。
func rollback(result *types.OptimizedPrompt, reason string) {
	result.Status = types.StatusRolledBack
	result.RollbackReason = reason
	result.OptimizedMessages = types.CloneMessages(result.OriginalMessages)
	result.Warnings = append(result.Warnings, "已自动回滚到原始 Prompt")
}

func buildWorkingMessages(req *types.PromptRequest, analyzed *types.AnalyzedPrompt, cfg types.RuleConfig) []optimizer.WorkingMessage {
	recentFrom := len(req.Messages) - cfg.KeepRecentMessages
	out := make([]optimizer.WorkingMessage, 0, len(req.Messages))

	for i, m := range req.Messages {
		am := analyzed.Messages[i]
		frags := make([]types.ProtectedFragment, len(am.Fragments))
		copy(frags, am.Fragments)

		content := m.Content
		// 逆序替换：从后往前替换，避免前面的字节偏移失效。
		for k := len(frags) - 1; k >= 0; k-- {
			f := &frags[k]
			if f.Start < 0 || f.End > len(content) || f.End <= f.Start {
				continue
			}
			f.Placeholder = uniquePlaceholder(i, k, m.Content)
			content = content[:f.Start] + f.Placeholder + content[f.End:]
		}

		out = append(out, optimizer.WorkingMessage{
			Index:            i,
			Role:             m.Role,
			Category:         am.Category,
			Original:         m.Content,
			Content:          content,
			Fragments:        frags,
			MessageProtected: am.Protected,
			Recent:           i >= recentFrom,
		})
	}
	return out
}

// restoreMessages 将占位符还原为原始保护片段，并检查丢失/重复。
func restoreMessages(original []types.Message, working []optimizer.WorkingMessage) ([]types.Message, []types.ProtectedFragment, []string) {
	out := make([]types.Message, len(original))
	fragments := make([]types.ProtectedFragment, 0)
	var warnings []string

	for i := range original {
		msg := original[i]
		if i < len(working) {
			content := working[i].Content
			for _, f := range working[i].Fragments {
				if f.Placeholder == "" {
					continue
				}
				switch count := strings.Count(content, f.Placeholder); {
				case count == 0:
					warnings = append(warnings, fmt.Sprintf("消息 %d 保护片段丢失（%s）", i, f.Type))
				case count > 1:
					warnings = append(warnings, fmt.Sprintf("消息 %d 保护片段重复（%s）", i, f.Type))
				}
				content = strings.ReplaceAll(content, f.Placeholder, f.Original)
				fragments = append(fragments, f)
			}
			msg.Content = content
		}
		out[i] = msg
	}
	return out, fragments, warnings
}

func uniquePlaceholder(msgIndex, fragIndex int, original string) string {
	for {
		ph := fmt.Sprintf("⟦MFP-%d-%d-%s⟧", msgIndex+1, fragIndex+1, randomHex(4))
		if !strings.Contains(original, ph) {
			return ph
		}
	}
}

func applyOptions(cfg *types.RuleConfig, opts types.Options) {
	if opts.OptimizeSystem {
		cfg.OptimizeSystem = true
	}
	if opts.CompressHistory {
		cfg.CompressHistory = true
	}
	if opts.KeepRecentMessages >= 2 {
		cfg.KeepRecentMessages = opts.KeepRecentMessages
	}
	if len(opts.ProtectKeywords) > 0 {
		cfg.ProtectedKeywords = append(cfg.ProtectedKeywords, opts.ProtectKeywords...)
	}
	if opts.MinSizeRatio > 0 && opts.MinSizeRatio <= 1 {
		cfg.MinSizeRatio = opts.MinSizeRatio
	}
}

func cloneRequest(req *types.PromptRequest) *types.PromptRequest {
	clone := *req
	clone.Messages = types.CloneMessages(req.Messages)
	return &clone
}

func estimateTokens(msgs []types.Message, tools []json.RawMessage) int64 {
	est := make([]tokenizer.Message, 0, len(msgs))
	for _, m := range msgs {
		est = append(est, tokenizer.Message{Role: m.Role, Content: m.Content})
	}
	total := int64(tokenizer.EstimateMessages(est))
	for _, raw := range tools {
		total += int64(tokenizer.EstimateText(string(raw)))
	}
	return total
}

func totalRunes(msgs []types.Message) int {
	total := 0
	for _, m := range msgs {
		total += utf8.RuneCountInString(m.Content)
	}
	return total
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}
