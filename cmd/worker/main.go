// Package main is the Worker entry point for ModelFlow AI.
// It consumes the durable task queue (PostgreSQL SKIP LOCKED) and executes
// compensation handlers: ledger settle/record retry and budget release retry.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelflow/modelflow/internal/budget"
	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/cost"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/logging"
	"github.com/modelflow/modelflow/internal/quality"
	"github.com/modelflow/modelflow/internal/sandbox"
	sandboxrepo "github.com/modelflow/modelflow/internal/sandbox/repository"
	"github.com/modelflow/modelflow/internal/worker/handler"
	"github.com/modelflow/modelflow/internal/worker/repository"
	workersvc "github.com/modelflow/modelflow/internal/worker/service"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
)

func main() {
	slog.Info("ModelFlow AI Worker starting...")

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

	// 预算与计量模块提供幂等的 Settle/Release/Record，补偿处理器直接复用。
	costModule := cost.New(db)
	budgetModule := budget.New(db)
	compensation := handler.New(budgetModule.Service(), costModule.Meter())

	repo := repository.NewQueueRepo(db)
	worker := workersvc.New(repo, workersvc.Config{
		PollInterval: cfg.Queue.PollInterval,
		Concurrency:  cfg.Queue.Concurrency,
	})
	for taskType, h := range compensation.Handlers() {
		worker.Register(taskType, h)
	}
	// 调优 #7：告警 Webhook 通知投递（API 进程入队，Worker 投递）。
	worker.Register(wtypes.TaskNotifyWebhook,
		handler.NewWebhook(handler.NewHTTPWebhookNotifier(5*time.Second)).Handle)
	// P1-3：质量画像刷新（异步统计），与补偿任务共用持久化队列。
	qualityModule, err := quality.New(db)
	if err != nil {
		slog.Error("failed to initialize quality module for profile refresh", "error", err)
		os.Exit(1)
	}
	for taskType, h := range qualityModule.Handlers() {
		worker.Register(taskType, h)
	}
	// P1-2：只有 Sandbox Worker 注册 Docker 执行器；API 进程永不接触 Docker。
	// Flag 默认关闭，必须显式开启才会消费 code_sandbox_run 任务。
	if cfg.Feature.CodeSandbox {
		sandboxCfg := sandbox.Config{
			DockerBinary: cfg.Sandbox.DockerBinary, ImageGo: cfg.Sandbox.ImageGo,
			ImagePython: cfg.Sandbox.ImagePython, ImageNode: cfg.Sandbox.ImageNode,
			Timeout: cfg.Sandbox.Timeout, MemoryMB: cfg.Sandbox.MemoryMB,
			CPUs: cfg.Sandbox.CPUs, PIDs: cfg.Sandbox.PIDs,
			MaxOutputBytes: cfg.Sandbox.MaxOutputBytes, MaxSourceBytes: cfg.Sandbox.MaxSourceBytes,
		}
		worker.Register(wtypes.TaskCodeSandboxRun,
			sandbox.NewJobHandler(sandboxrepo.NewJobRepo(db), sandbox.NewDockerRunner(sandboxCfg)))
		slog.Info("code sandbox worker enabled", "docker", sandboxCfg.DockerBinary)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 可观测性：Worker 复用 API 的 metrics 开关与 Bearer 令牌，按独立端口暴露
	// 队列处理量/失败量等进程内指标（Prometheus target worker:9091）。
	metricsAddr := cfg.Queue.MetricsAddr
	if !cfg.Observability.MetricsEnabled {
		metricsAddr = ""
	}
	metricsSrv := newMetricsServer(metricsAddr, cfg.Observability.MetricsToken)
	if metricsSrv != nil {
		go func() {
			slog.Info("worker metrics endpoint started", "addr", metricsAddr, "path", "/metrics")
			if err := metricsSrv.ListenAndServe(); err != nil && !isServerClosed(err) {
				slog.Warn("worker metrics endpoint stopped", "error", err)
			}
		}()
		defer shutdownMetricsServer(metricsSrv)
	}

	// F1-6 兜底：定时清理过期未结算的预算预留（release 失败且补偿尚未重试的窗口）。
	// 默认 2 分钟一次，可用 MOMELFLOW_BUDGET_REAP_INTERVAL 覆盖；预留 15 分钟后过期。
	reapInterval := 2 * time.Minute
	if v := os.Getenv("MOMELFLOW_BUDGET_REAP_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			reapInterval = d
		} else {
			slog.Warn("invalid MOMELFLOW_BUDGET_REAP_INTERVAL, using default", "value", v)
		}
	}
	go func() {
		ticker := time.NewTicker(reapInterval)
		defer ticker.Stop()
		reap := func() {
			reapCtx, reapCancel := context.WithTimeout(ctx, 30*time.Second)
			defer reapCancel()
			n, err := budgetModule.Service().ReapExpired(reapCtx)
			if err != nil {
				slog.Warn("budget reservation reap failed", "error", err)
			} else if n > 0 {
				slog.Info("budget reservations reaped", "count", n)
			}
		}
		reap() // 启动即清理一次
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reap()
			}
		}
	}()
	slog.Info("budget reservation reaper started", "interval", reapInterval.String())

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-signals
		slog.Info("worker shutdown signal received", "signal", sig.String())
		cancel()
	}()

	slog.Info("worker ready, consuming task queue")
	if err := worker.Run(ctx); err != nil {
		slog.Error("worker loop exited with error", "error", err)
		os.Exit(1)
	}
	slog.Info("worker stopped gracefully")
}
