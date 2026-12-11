package service

import (
	"context"
	"encoding/json"
	"log/slog"

	ctxengine "github.com/modelflow/modelflow/internal/prompt/context"
	"github.com/modelflow/modelflow/internal/prompt/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// CompressionStore 是上下文压缩记录的持久化接口（由 repository 实现）。
type CompressionStore interface {
	Save(ctx context.Context, in types.ContextCommitInput) (*types.ContextCommitRecord, error)
	GetByID(ctx context.Context, id string) (*types.ContextCommitDetail, error)
}

// ContextService 编排上下文压缩 Pipeline 与压缩结果落库。
//
// 落库失败不影响压缩结果本身，只在 Warnings 中提示，避免阻断请求链路。
type ContextService struct {
	pipeline *ctxengine.Pipeline
	store    CompressionStore
}

// NewContextService 创建上下文压缩服务；store 允许为 nil（不落库）。
func NewContextService(pipeline *ctxengine.Pipeline, store CompressionStore) *ContextService {
	return &ContextService{pipeline: pipeline, store: store}
}

// Compress 执行一次上下文压缩，并在产出新版本时落库。
func (s *ContextService) Compress(ctx context.Context, in ctxengine.PipelineInput) (*ctxengine.CompressionResult, error) {
	if s == nil || s.pipeline == nil {
		return nil, apperrors.New(apperrors.ErrInternal, "context compression pipeline unavailable", nil)
	}
	if in.RequestID == "" {
		in.RequestID = "ctx-" + randomHex(12)
	}

	result := s.pipeline.Run(ctx, in)
	s.persist(ctx, in, &result)
	return &result, nil
}

// Get 查询压缩记录与快照（request_id → compression_id → 原始/压缩/摘要）。
func (s *ContextService) Get(ctx context.Context, id string) (*types.ContextCommitDetail, error) {
	if s == nil || s.store == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "context compression record not found", nil)
	}
	return s.store.GetByID(ctx, id)
}

// persist 保存压缩结果；仅 succeeded / rolled_back 会产生需要追溯的记录。
func (s *ContextService) persist(ctx context.Context, in ctxengine.PipelineInput, result *ctxengine.CompressionResult) {
	if s.store == nil {
		return
	}
	status := string(result.Status)
	if status != string(ctxengine.StatusSucceeded) && status != string(ctxengine.StatusRolledBack) {
		return
	}

	budgetJSON, err := json.Marshal(result.Budget)
	if err != nil {
		slog.Warn("failed to marshal compression budget", "request_id", in.RequestID, "error", err)
		return
	}
	policyJSON, err := json.Marshal(result.Policy)
	if err != nil {
		slog.Warn("failed to marshal compression policy", "request_id", in.RequestID, "error", err)
		return
	}
	originalSnapshot, err := json.Marshal(result.OriginalMsgs)
	if err != nil {
		slog.Warn("failed to marshal original context snapshot", "request_id", in.RequestID, "error", err)
		return
	}
	compressedSnapshot := []byte(nil)
	if result.Status == ctxengine.StatusSucceeded {
		compressedSnapshot, err = json.Marshal(result.CompressedMsgs)
		if err != nil {
			slog.Warn("failed to marshal compressed context snapshot", "request_id", in.RequestID, "error", err)
			return
		}
	}

	rec, err := s.store.Save(ctx, types.ContextCommitInput{
		RequestID:           in.RequestID,
		TenantID:            in.TenantID,
		ModelID:             in.ModelID,
		Status:              status,
		OriginalTokens:      result.OriginalTokens,
		CompressedTokens:    result.CompressedTokens,
		SavedTokens:         result.SavedTokens,
		SavingRatio:         result.SavingRatio,
		Budget:              budgetJSON,
		Policy:              policyJSON,
		Summarized:          result.Summarized,
		SummaryTokens:       result.SummaryTokens,
		SummaryModel:        result.SummaryModel,
		SummaryInputTokens:  result.SummaryInputTokens,
		SummaryOutputTokens: result.SummaryOutputTokens,
		SummaryCost:         result.SummaryCost,
		SummaryDurationMs:   result.SummaryDurationMs,
		SummarizedMessages:  result.SummarizedMessages,
		Warnings:            result.Warnings,
		RollbackReason:      result.RollbackReason,
		DurationMs:          result.DurationMs,
		OriginalSnapshot:    string(originalSnapshot),
		CompressedSnapshot:  string(compressedSnapshot),
		SummarySnapshot:     result.Summary,
	})
	if err != nil {
		slog.Warn("failed to persist context compression record",
			"request_id", in.RequestID, "error", err)
		result.Warnings = append(result.Warnings, "压缩记录持久化失败："+err.Error())
		return
	}
	result.CompressionID = rec.ID
}
