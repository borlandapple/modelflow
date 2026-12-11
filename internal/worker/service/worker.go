// Package service 实现 Worker 的轮询循环、任务分发与指数退避重试。
package service

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"time"

	"github.com/modelflow/modelflow/internal/observability/metrics"
	"github.com/modelflow/modelflow/internal/worker/repository"
	"github.com/modelflow/modelflow/internal/worker/types"
)

// Config 是 Worker 运行参数。
type Config struct {
	PollInterval time.Duration
	Concurrency  int
	BatchSize    int
	StaleAfter   time.Duration
	BaseBackoff  time.Duration
	MaxBackoff   time.Duration
}

// DefaultConfig 返回默认参数。
func DefaultConfig() Config {
	return Config{
		PollInterval: 5 * time.Second,
		Concurrency:  4,
		BatchSize:    16,
		StaleAfter:   2 * time.Minute,
		BaseBackoff:  1 * time.Second,
		MaxBackoff:   5 * time.Minute,
	}
}

// Worker 是队列消费者。
type Worker struct {
	repo     *repository.QueueRepo
	cfg      Config
	handlers map[string]types.Handler
	workerID string
	mu       sync.RWMutex
	rand     *rand.Rand
}

// New 创建 Worker 实例。
func New(repo *repository.QueueRepo, cfg Config) *Worker {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 5 * time.Second
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = cfg.Concurrency
	}
	if cfg.StaleAfter <= 0 {
		cfg.StaleAfter = 2 * time.Minute
	}
	if cfg.BaseBackoff <= 0 {
		cfg.BaseBackoff = time.Second
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = 5 * time.Minute
	}
	return &Worker{
		repo:     repo,
		cfg:      cfg,
		handlers: make(map[string]types.Handler),
		workerID: fmt.Sprintf("worker-%d-%d", time.Now().UnixNano(), time.Now().Unix()),
		rand:     rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Register 注册任务类型处理器。重复注册会覆盖（用于测试注入）。
func (w *Worker) Register(taskType string, handler types.Handler) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.handlers[taskType] = handler
}

// Run 启动轮询循环，直到 ctx 取消。
func (w *Worker) Run(ctx context.Context) error {
	slog.Info("worker loop started", "worker_id", w.workerID,
		"poll_interval", w.cfg.PollInterval, "concurrency", w.cfg.Concurrency)

	ticker := time.NewTicker(w.cfg.PollInterval)
	defer ticker.Stop()

	// 启动时立即消费一次，避免首次延迟。
	w.poll(ctx)

	for {
		select {
		case <-ctx.Done():
			slog.Info("worker loop stopped", "worker_id", w.workerID)
			return nil
		case <-ticker.C:
			w.poll(ctx)
		}
	}
}

// poll 执行一轮：认领任务并并发处理。
func (w *Worker) poll(ctx context.Context) {
	tasks, err := w.repo.Claim(ctx, w.workerID, w.cfg.BatchSize, w.cfg.StaleAfter)
	if err != nil {
		slog.Warn("worker claim failed", "worker_id", w.workerID, "error", err)
		return
	}
	if len(tasks) == 0 {
		return
	}
	slog.Debug("worker claimed tasks", "worker_id", w.workerID, "count", len(tasks))

	var wg sync.WaitGroup
	sem := make(chan struct{}, w.cfg.Concurrency)
	for _, task := range tasks {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(t *types.Task) {
			defer wg.Done()
			defer func() { <-sem }()
			w.execute(ctx, t)
		}(task)
	}
	wg.Wait()
}

// execute 处理一条任务并按结果更新状态。
func (w *Worker) execute(ctx context.Context, task *types.Task) {
	w.mu.RLock()
	handler, ok := w.handlers[task.TaskType]
	w.mu.RUnlock()
	if !ok {
		metrics.WorkerTasksTotal.With(task.TaskType, "unregistered").Inc()
		err := fmt.Errorf("unregistered task type: %s", task.TaskType)
		slog.Error("worker task skipped", "task_id", task.ID, "error", err)
		_ = w.repo.Fail(ctx, task, err, w.backoff(task.Attempts))
		return
	}

	start := time.Now()
	err := handler(ctx, task)
	latency := time.Since(start)
	if err != nil {
		metrics.WorkerTasksTotal.With(task.TaskType, "failed").Inc()
		backoff := w.backoff(task.Attempts)
		slog.Warn("worker task failed", "task_id", task.ID, "task_type", task.TaskType,
			"attempt", task.Attempts, "max_attempts", task.MaxAttempts,
			"backoff", backoff.String(), "error", err)
		if failErr := w.repo.Fail(ctx, task, err, backoff); failErr != nil {
			slog.Error("worker fail update failed", "task_id", task.ID, "error", failErr)
		}
		return
	}

	if completeErr := w.repo.Complete(ctx, task, types.Result{
		Message: "compensation completed", Attempts: task.Attempts, Completed: true,
	}); completeErr != nil {
		slog.Error("worker complete update failed", "task_id", task.ID, "error", completeErr)
		return
	}
	metrics.WorkerTasksTotal.With(task.TaskType, "success").Inc()
	slog.Info("worker task completed", "task_id", task.ID, "task_type", task.TaskType,
		"attempt", task.Attempts, "latency_ms", latency.Milliseconds())
}

// backoff 计算指数退避 + Full Jitter（AWS 推荐），避免惊群。
func (w *Worker) backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	exp := w.cfg.BaseBackoff * time.Duration(1<<uint(min(attempt-1, 10)))
	if exp > w.cfg.MaxBackoff {
		exp = w.cfg.MaxBackoff
	}
	return time.Duration(w.rand.Int63n(int64(exp) + 1))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
