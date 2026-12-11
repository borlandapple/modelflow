// Package prompt 装配 Prompt 引擎：结构分析、规则优化、智能优化、验证与快照存储。
//
// 纯规则能力不依赖 Provider；摘要与智能优化通过 AuxPorts 由 Application 层注入。
package prompt

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/modelflow/modelflow/internal/database"
	ctxengine "github.com/modelflow/modelflow/internal/prompt/context"
	"github.com/modelflow/modelflow/internal/prompt/handler"
	promptiface "github.com/modelflow/modelflow/internal/prompt/ifaces"
	"github.com/modelflow/modelflow/internal/prompt/repository"
	"github.com/modelflow/modelflow/internal/prompt/service"
)

// AuxPorts 是 Prompt 模块依赖的外部模型端口；零值表示不启用对应能力。
type AuxPorts struct {
	// Summarizer 用于上下文压缩的 LLM 摘要。
	Summarizer ctxengine.Summarizer
	// Optimizer 用于智能 Prompt 优化。
	Optimizer promptiface.OptimizationModelExecutor
	// BenefitPriceLookup 返回模型每 1K 输入 Token 单价（P1-7 净收益）；nil 时按 unpriced 降级。
	BenefitPriceLookup func(ctx context.Context, modelID string) (float64, error)
	// IntelligentOptimizerEnabled 由 MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER 注入。
	// 指针语义：nil 表示未显式配置（默认开启），非 nil 时按值强制全局开关。
	IntelligentOptimizerEnabled *bool
}

// Module 是完整装配后的 Prompt 模块。
type Module struct {
	engine      *service.PromptEngine
	records     *repository.OptimizationRecordRepo
	context     *service.ContextService
	templates   *service.TemplateService
	maxBodySize int64 // 管理 API 请求体上限，来自 Server.MaxRequestBody
}

// New 创建 Prompt 模块。maxBody 可选：由 Server.MaxRequestBody 统一注入；
// 缺省时 handler 回退到自身默认值，兼容独立使用与单测。
func New(db *database.DB, aux AuxPorts, maxBody ...int64) *Module {
	records := repository.NewOptimizationRecordRepo(db)
	rules := repository.NewOptimizationRuleRepo(db)
	engine := service.NewPromptEngine(records, rules, aux.Optimizer)
	if aux.BenefitPriceLookup != nil {
		engine.SetBenefitPricer(aux.BenefitPriceLookup)
	}
	if aux.IntelligentOptimizerEnabled != nil {
		engine.SetIntelligentOptimizerEnabled(*aux.IntelligentOptimizerEnabled)
	}

	pipelineOpts := make([]ctxengine.Option, 0, 1)
	if aux.Summarizer != nil {
		pipelineOpts = append(pipelineOpts, ctxengine.WithSummarizer(aux.Summarizer))
	}
	contextRecords := repository.NewContextRecordRepo(db)
	contextSvc := service.NewContextService(ctxengine.NewPipeline(nil, pipelineOpts...), contextRecords)
	templateSvc := service.NewTemplateService(repository.NewTemplateRepo(db))

	// 日志应反映真实生效的全局开关值，而非 executor 是否注入：
	// 当 MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER=false 时，executor 仍非 nil，
	// 但实际执行时强制跳过智能优化。
	intelligentEnabled := aux.Optimizer != nil
	if aux.IntelligentOptimizerEnabled != nil {
		intelligentEnabled = *aux.IntelligentOptimizerEnabled && aux.Optimizer != nil
	}
	slog.Info("prompt module initialized",
		"summarizer_enabled", aux.Summarizer != nil,
		"intelligent_optimizer_enabled", intelligentEnabled)
	var limit int64
	if len(maxBody) > 0 {
		limit = maxBody[0]
	}
	return &Module{engine: engine, records: records, context: contextSvc, templates: templateSvc, maxBodySize: limit}
}

// Engine 返回 Prompt 引擎（实现 prompt/interface.PromptOptimizer）。
func (m *Module) Engine() *service.PromptEngine { return m.engine }

// RegisterRoutes 注册 Prompt 管理 API 路由。
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	h := handler.NewHandler(m.engine, m.maxBodySize)
	ctxHandler := handler.NewContextHandler(m.context)
	tplHandler := handler.NewTemplateHandler(m.templates)

	mux.HandleFunc("POST /api/v1/prompts/optimize", h.Optimize)
	mux.HandleFunc("POST /api/v1/prompts/validate", h.Validate)
	mux.HandleFunc("GET /api/v1/prompts/optimizations/{id}", h.GetOptimization)
	mux.HandleFunc("GET /api/v1/prompts/optimizations", h.ListOptimizations)
	mux.HandleFunc("GET /api/v1/prompts/rules", h.GetRules)
	mux.HandleFunc("PUT /api/v1/prompts/rules", h.UpdateRules)
	mux.HandleFunc("POST /api/v1/prompts/context/compress", ctxHandler.Compress)
	mux.HandleFunc("GET /api/v1/prompts/context/compressions/{id}", ctxHandler.GetCompression)
	mux.HandleFunc("GET /api/v1/prompts/templates", tplHandler.List)
	mux.HandleFunc("POST /api/v1/prompts/templates", tplHandler.Create)
	mux.HandleFunc("GET /api/v1/prompts/templates/{id}", tplHandler.Get)
	mux.HandleFunc("PUT /api/v1/prompts/templates/{id}", tplHandler.Update)
	mux.HandleFunc("POST /api/v1/prompts/templates/{id}/render", tplHandler.Render)

	slog.Info("prompt management routes registered")
}
