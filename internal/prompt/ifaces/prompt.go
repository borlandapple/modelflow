// Package iface 定义 Prompt 模块对外的接口（由 Application 消费）。
package iface

import (
	"context"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

// PromptOptimizer 是 Application 依赖的 Prompt 优化接口。
type PromptOptimizer interface {
	// Optimize 执行规则优化。
	Optimize(ctx context.Context, req *types.PromptRequest) (*types.OptimizedPrompt, error)
	// Validate 验证优化结果（单独调用，用于测试/管理）。
	Validate(ctx context.Context, optimized *types.OptimizedPrompt, original *types.PromptRequest) (*types.ValidationResult, error)
}
