// Package main is the API Server entry point for ModelFlow AI.
// It bootstraps configuration, infrastructure, modules, and starts the HTTP server.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/modelflow/modelflow/internal/alert"
	"github.com/modelflow/modelflow/internal/app"
	"github.com/modelflow/modelflow/internal/audit"
	"github.com/modelflow/modelflow/internal/auth"
	"github.com/modelflow/modelflow/internal/budget"
	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/cost"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/gateway"
	"github.com/modelflow/modelflow/internal/logging"
	"github.com/modelflow/modelflow/internal/observability/tracing"
	"github.com/modelflow/modelflow/internal/prompt"
	promptrewrite "github.com/modelflow/modelflow/internal/prompt/rewriter"
	"github.com/modelflow/modelflow/internal/provider"
	providerretry "github.com/modelflow/modelflow/internal/provider/retry"
	"github.com/modelflow/modelflow/internal/quality"
	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	qrepository "github.com/modelflow/modelflow/internal/quality/repository"
	"github.com/modelflow/modelflow/internal/router"
	rservice "github.com/modelflow/modelflow/internal/router/service"
	"github.com/modelflow/modelflow/internal/sandbox"
	sandboxrepo "github.com/modelflow/modelflow/internal/sandbox/repository"
	"github.com/modelflow/modelflow/internal/worker"
	workerrepo "github.com/modelflow/modelflow/internal/worker/repository"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
)

// qualityHistoryReader 把 Quality 模块的历史聚合适配为 Router 的 QualityReader 端口。
func qualityHistoryReader(repo *qrepository.ModelHistoryRepo) rservice.QualityReader {
	return func(ctx context.Context) (map[string]rservice.QualitySample, error) {
		m, err := repo.GetModelQualitySummary(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[string]rservice.QualitySample, len(m))
		for id, s := range m {
			out[id] = rservice.QualitySample{AvgScore: s.AvgScore, Samples: s.Samples}
		}
		return out, nil
	}
}

func main() {
	slog.Info("ModelFlow AI API Server starting...")

	// 1. Load configuration
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// P2-1: structured, redacted, config-driven logging (M11).
	closeLog, err := logging.Setup(cfg.Logging)
	if err != nil {
		slog.Error("failed to setup logging", "error", err)
		os.Exit(1)
	}
	defer func() { _ = closeLog() }()

	slog.Info("config loaded", "server_addr", cfg.Server.Addr,
		"log_format", cfg.Logging.Format, "log_level", cfg.Logging.Level,
		"metrics_enabled", cfg.Observability.MetricsEnabled, "metrics_path", cfg.Observability.MetricsPath,
		"otel_enabled", cfg.Observability.OTelEnabled, "otel_sample_rate", cfg.Observability.OTelSampleRate)

	// OTel 链路追踪：OTLP/HTTP JSON 手写 exporter，关闭时 tracer=nil 零开销。
	tracer := tracing.New(cfg.Observability.OTelEndpoint, cfg.Observability.OTelServiceName,
		cfg.Observability.OTelEnabled, cfg.Observability.OTelSampleRate, 3*time.Second)
	defer func() {
		if tracer != nil {
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = tracer.Shutdown(flushCtx)
		}
	}()
	if tracer != nil {
		slog.Info("otel tracing enabled", "endpoint", cfg.Observability.OTelEndpoint,
			"service_name", cfg.Observability.OTelServiceName)
	}

	// Provider 出站重试：指数退避 + full jitter，尊重 Retry-After。
	// 适配器在拿到 200 响应前重试；流式不做回放式重试。
	providerretry.SetDefaultPolicy(providerretry.Policy{
		MaxAttempts: cfg.ProviderRetry.MaxAttempts,
		BaseDelay:   cfg.ProviderRetry.BaseDelay,
		MaxDelay:    cfg.ProviderRetry.MaxDelay,
	})

	// 2. Initialize database
	dbCfg := database.Config{
		Host:        cfg.Database.Host,
		Port:        cfg.Database.Port,
		Name:        cfg.Database.Name,
		User:        cfg.Database.User,
		Password:    cfg.Database.Password,
		SSLMode:     cfg.Database.SSLMode,
		MaxOpen:     cfg.Database.MaxOpen,
		MaxIdle:     cfg.Database.MaxIdle,
		MaxLifetime: cfg.Database.MaxLifetime,
	}
	db, err := database.New(dbCfg)
	if err != nil {
		slog.Error("failed to connect database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	slog.Info("database connected")

	// 3. Run auto-migrations (if enabled)
	if cfg.Database.AutoMigrate {
		slog.Info("running auto-migrations...")
		if err := database.Migrate(context.Background(), db); err != nil {
			slog.Error("migration failed", "error", err)
			os.Exit(1)
		}
		slog.Info("migrations completed")
	}

	// 4. Initialize Provider module (P02)
	providerModule, err := provider.New(db, cfg)
	if err != nil {
		slog.Error("failed to initialize provider module", "error", err)
		os.Exit(1)
	}

	// Load provider configs from DB and start background health scheduler
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := providerModule.LoadFromDB(ctx); err != nil {
		slog.Error("failed to load providers from DB", "error", err)
		// Non-fatal — server can start with no providers
	}
	providerModule.Start(ctx)

	// 5. Initialize Cost & Budget modules (P03)
	costModule := cost.New(db)
	budgetModule := budget.New(db)

	// 5.1 Initialize Prompt module (P04 rule engine + P06 aux model ports)
	auxModelSvc := app.NewAuxModelService(db, providerModule.Manager(), costModule.Meter())
	promptModule := prompt.New(db, prompt.AuxPorts{
		Summarizer: auxModelSvc,
		Optimizer:  auxModelSvc,
		// F1-4 治理：让 FAQ 承诺的「全局关闭智能优化」真正生效。
		IntelligentOptimizerEnabled: &cfg.Feature.IntelligentOptimizer,
		// P1-7：Predict 1000 输入 Token 的 InputCost 即每 1K 单价，供净收益计算。
		BenefitPriceLookup: func(ctx context.Context, modelID string) (float64, error) {
			p, err := costModule.Meter().Predict(ctx, modelID, 1000, 0)
			if err != nil {
				return 0, err
			}
			return p.InputCost, nil
		},
	}, int64(cfg.Server.MaxRequestBody))

	// 6. Initialize Quality module (P08) — Feature.QualityEngine 的首个消费者。
	// P1-1：LLM Judge 默认关闭；开启后通过 AuxModelService 走统一 Provider 链路，
	// 其 Token/费用由 AuxModelService 记入 usage_ledger。
	var judge qiface.Judge
	if cfg.Feature.JudgeEnabled {
		judge = app.NewQualityJudge(auxModelSvc, cfg.Feature.JudgeModelHint)
		slog.Info("LLM judge enabled", "model_hint", cfg.Feature.JudgeModelHint)
	}
	qualityModule, err := quality.New(db, judge)
	if err != nil {
		slog.Error("failed to initialize quality module", "error", err)
		os.Exit(1)
	}
	var qualityEvaluator qiface.QualityEvaluator // nil = 质量引擎关闭
	if cfg.Feature.QualityEngine {
		qualityEvaluator = qualityModule.Evaluator()
	} else {
		slog.Info("quality engine disabled by feature flag")
	}

	// 7. Initialize Router module (P07 AUTO intelligent routing)
	routerModule, err := router.New(db, costModule.Meter(), budgetModule.Service(), providerModule.Manager())
	if err != nil {
		slog.Error("failed to initialize router module", "error", err)
		os.Exit(1)
	}
	// P08：质量历史回灌路由评分（TASK-P08-007）
	routerModule.Service().SetQualityReader(qualityHistoryReader(qualityModule.History()), 5)
	// P1-4：AUTO 路由隐私硬约束（默认关闭，环境变量打开）
	routerModule.SetPrivacyEnforced(cfg.Feature.PrivacyEnforced)
	if cfg.Feature.PrivacyEnforced {
		slog.Info("routing privacy enforcement enabled")
	}
	// 复杂任务事前升云：Score/置信度达标时云候选优先，本地作为质量升级备选。
	routerModule.SetComplexityCloud(cfg.Feature.ComplexityCloudEnabled,
		cfg.Feature.ComplexityCloudScoreThreshold, cfg.Feature.ComplexityCloudMinConfidence)
	if cfg.Feature.ComplexityCloudEnabled {
		slog.Info("complexity-based cloud escalation enabled",
			"score_threshold", cfg.Feature.ComplexityCloudScoreThreshold,
			"min_confidence", cfg.Feature.ComplexityCloudMinConfidence)
	}
	// M2：在线学习（UCB 探索-利用），默认关闭；静态质量分仍是冷启动先验。
	routerModule.Service().SetLearning(rservice.LearningConfig{
		Enabled:       cfg.RouterLearning.Enabled,
		ExploreRatio:  cfg.RouterLearning.ExploreRatio,
		MinSamples:    cfg.RouterLearning.MinSamples,
		UCBScale:      cfg.RouterLearning.UCBScale,
		RewardQuality: cfg.RouterLearning.RewardQuality,
		RewardCost:    cfg.RouterLearning.RewardCost,
		RewardLatency: cfg.RouterLearning.RewardLatency,
		LockedModels:  strings.Split(cfg.RouterLearning.LockedModels, ","),
	})
	if cfg.RouterLearning.Enabled {
		slog.Info("router online learning enabled",
			"explore_ratio", cfg.RouterLearning.ExploreRatio,
			"min_samples", cfg.RouterLearning.MinSamples,
			"locked_models", cfg.RouterLearning.LockedModels)
	}

	// 7.1 Initialize Auth module (login + JWT revocation + refresh + RBAC + API Key)
	authModule, err := auth.New(db, cfg)
	if err != nil {
		slog.Error("failed to initialize auth module", "error", err)
		os.Exit(1)
	}

	// 8. Initialize Gateway (HTTP framework) with the real Provider-backed ChatService
	chatSvc := app.NewChatService(providerModule.Manager(), db, costModule.Meter(), budgetModule.Service(), routerModule.Router(), qualityEvaluator)
	// OTel：chat 主链路、Provider 执行层与 Quality 模块内部埋 span（nil tracer = 零开销）。
	chatSvc.SetTracer(tracer)
	providerModule.Manager().SetTracer(tracer)
	qualityModule.SetTracer(tracer)
	// F1-4：预算拦截受 Feature.AutoBudget 控制；关闭后跳过预留/结算，避免预期外扣费。
	chatSvc.SetAutoBudget(cfg.Feature.AutoBudget)
	if !cfg.Feature.AutoBudget {
		slog.Info("auto budget disabled by feature flag (no reservation/settlement)")
	}

	// 精确响应缓存：命中直接回放，跳过整条记账链路（不记 token 成本）。
	// 默认关闭；迁移 0046 未应用时查询失败自动降级为未命中。
	if cfg.ResponseCache.Enabled {
		chatSvc.SetResponseCache(app.NewDBResponseCache(db, cfg.ResponseCache.TTL))
		slog.Info("response cache enabled", "ttl", cfg.ResponseCache.TTL.String())
	}

	// 结构化 Prompt 改写：AUTO 请求先由本地 AI 改写成五段式 Prompt，
	// 再交给 router.Decide 做复杂度判断与候选分配；失败自动降级原文。
	if cfg.Feature.PromptOptimization && cfg.Feature.StructuredPromptRewrite {
		chatSvc.SetPromptRewriter(promptrewrite.New(auxModelSvc),
			time.Duration(cfg.Feature.StructuredPromptTimeoutMs)*time.Millisecond)
		slog.Info("structured prompt rewrite enabled",
			"timeout_ms", cfg.Feature.StructuredPromptTimeoutMs)
	} else {
		slog.Info("structured prompt rewrite disabled by feature flag")
	}

	// 8.0 Async compensation: 结算/记账/释放失败写 Outbox，由 Worker 异步重试（P0-1）。
	// 迁移 0019 未应用时 Emit 会失败，但 emitCompensation 只记日志，不影响主链路。
	queueRepo := workerrepo.NewQueueRepo(db)
	chatSvc.SetOutbox(worker.NewEmitter(queueRepo))
	// P1-3：画像刷新走同一 Outbox，Worker 异步统计，不阻塞请求。
	qualityModule.UseProfileRefreshEmitter(quality.NewProfileRefreshEmitter(worker.NewEmitter(queueRepo)))

	// P1-2：代码沙箱只入队；Docker 执行器仅存在于独立 Worker 进程。
	sandboxModule, err := sandbox.NewModule(db, sandbox.NewManager(sandboxrepo.NewJobRepo(db), worker.NewEmitter(queueRepo)))
	if err != nil {
		slog.Error("failed to initialize sandbox module", "error", err)
		os.Exit(1)
	}
	if cfg.Feature.CodeSandbox {
		qualityModule.UseSandbox(app.NewQualitySandbox(sandboxModule.Manager()))
		slog.Info("code sandbox submission enabled (async via outbox)")
	}

	// 7.2 Initialize Audit module (append-only log + 401/403 denial recording).
	auditModule := audit.New(db)

	// 调优 #7：成本/质量告警。评估器在 API 进程（读进程内 metrics 与 Provider 快照），
	// Webhook 通知以 Outbox 任务交给 Worker 异步投递，复用退避与死信。
	alertEmit := func(ctx context.Context, eventType, tenantID, aggregateID, idempotency string, payload, taskPayload any) error {
		_, err := queueRepo.Emit(ctx, &workerrepo.EventInput{
			TenantID: tenantID, EventType: eventType,
			AggregateType: "alert", AggregateID: aggregateID,
			Payload: payload, IdempotencyKey: idempotency,
		}, &workerrepo.TaskInput{
			TenantID: tenantID, TaskType: wtypes.TaskNotifyWebhook,
			Payload: taskPayload, IdempotencyKey: wtypes.TaskNotifyWebhook + ":" + idempotency,
			MaxAttempts: 5,
		})
		return err
	}
	alertModule := alert.New(db, cfg.Alert, providerModule.Manager().Snapshot, alertEmit)

	gwSrv := gateway.NewServerWithChatService(cfg, chatSvc, db)
	gwSrv.UseTracer(tracer)
	gwSrv.UseAuthVerifier(authModule.Verifier())
	gwSrv.UseAudit(auditModule.Writer(), auditModule.DenialAuditor())
	// P0-5：/v1/models 从 model_registry 返回当前租户的真实可用模型（不再用演示数据）。
	gwSrv.UseModels(providerModule.Catalog())

	// 8. Register management routes onto the shared mux
	//    These routes automatically inherit Gateway middleware chain
	//    (RequestID → TraceID → Recovery → AccessLog → CORS → Auth → RateLimit)
	providerModule.RegisterRoutes(gwSrv.Mux())
	costModule.RegisterRoutes(gwSrv.Mux())
	budgetModule.RegisterRoutes(gwSrv.Mux())
	promptModule.RegisterRoutes(gwSrv.Mux())
	routerModule.RegisterRoutes(gwSrv.Mux())
	qualityModule.RegisterRoutes(gwSrv.Mux())
	sandboxModule.RegisterRoutes(gwSrv.Mux())
	authModule.RegisterRoutes(gwSrv.Mux())
	auditModule.RegisterRoutes(gwSrv.Mux())
	alertModule.RegisterRoutes(gwSrv.Mux())

	// 9. Start HTTP server
	slog.Info("all modules initialized, starting HTTP server")
	// 告警评估器随服务生命周期启停（platform tenant 留空即评估全部规则）。
	alertModule.Start(context.Background(), "")

	errCh := make(chan error, 1)
	go func() {
		errCh <- gwSrv.Start()
	}()

	// 10. Wait for shutdown signal or server error
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	case sig := <-quit:
		slog.Info("received shutdown signal", "signal", sig)
	case <-ctx.Done():
		slog.Info("context cancelled")
	}

	// 11. Graceful shutdown
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	alertModule.Stop()
	providerModule.Stop()

	if err := gwSrv.Shutdown(shutdownCtx); err != nil {
		slog.Error("gateway shutdown error", "error", err)
	}

	slog.Info("server stopped")
}
