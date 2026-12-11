package app

import (
	"context"
	"errors"

	qiface "github.com/modelflow/modelflow/internal/quality/interface"
)

// judgeMaxTokens 限制 Judge 输出长度：结构化判定不需要长回复，
// 同时给带 thinking 的模型留足预算（过小的 max_tokens 会导致空输出）。
const judgeMaxTokens = 1024

// QualityJudge 把 AuxModelService 适配为 Quality 模块的 Judge 端口。
// 调用走统一的 Provider 链路，Token/费用由 AuxModelService best-effort 写入
// call_records + usage_ledger（独立 call_record，关联同一 request_id）。
type QualityJudge struct {
	aux       *AuxModelService
	modelHint string
}

// NewQualityJudge 创建 Judge 适配器；modelHint 为空时选注册表中可用的健康模型。
func NewQualityJudge(aux *AuxModelService, modelHint string) *QualityJudge {
	return &QualityJudge{aux: aux, modelHint: modelHint}
}

// Evaluate 执行一次 Judge 模型调用。失败向上返回，由 QualityService 降级为规则级评分。
func (j *QualityJudge) Evaluate(ctx context.Context, in qiface.JudgeInput) (*qiface.JudgeOutput, error) {
	if j == nil || j.aux == nil {
		return nil, errors.New("judge: aux model service unavailable")
	}
	hint := j.modelHint
	if hint == "" {
		hint = in.ModelHint
	}
	res, err := j.aux.call(ctx, auxCall{
		RequestID:    in.RequestID,
		TenantID:     in.TenantID,
		ModelHint:    hint,
		Purpose:      "judge",
		SystemPrompt: in.SystemPrompt,
		UserPrompt:   in.UserPrompt,
		MaxTokens:    judgeMaxTokens,
		Temperature:  auxDefaultTemperature,
	})
	if err != nil {
		return nil, err
	}
	out := &qiface.JudgeOutput{
		Content:      res.content,
		InputTokens:  res.inputTokens,
		OutputTokens: res.outputTokens,
		TotalTokens:  res.totalTokens,
		Cost:         res.cost,
		LatencyMs:    res.latencyMs,
	}
	if res.route != nil {
		out.Model = res.route.externalModel
	}
	return out, nil
}

var _ qiface.Judge = (*QualityJudge)(nil)
