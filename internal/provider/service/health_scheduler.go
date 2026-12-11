package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/modelflow/modelflow/internal/provider/repository"
)

// HealthScheduler periodically probes all registered providers for health.
// Runs on a configurable ticker (default 60s).
type HealthScheduler struct {
	manager *ProviderManager
	repo    *repository.ProviderRepo

	interval time.Duration
	timeout  time.Duration

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewHealthScheduler creates a new health scheduler.
func NewHealthScheduler(manager *ProviderManager, repo *repository.ProviderRepo) *HealthScheduler {
	return &HealthScheduler{
		manager:  manager,
		repo:     repo,
		interval: 60 * time.Second,
		// 火山方舟订阅套餐的 chat 探测本身就要 4s 左右，冷启动/TLS 握手或
		// 网络抖动时更容易超过 10s。过短的超时会把健康端点误判为 unhealthy
		// 并写回列表，出现"手动测试健康但列表红标"的假象。放宽到 30s。
		timeout: 30 * time.Second,
	}
}

// SetInterval overrides the default health check interval.
func (h *HealthScheduler) SetInterval(d time.Duration) {
	if d > 0 {
		h.interval = d
	}
}

// Start begins the periodic health checks (non-blocking).
func (h *HealthScheduler) Start(ctx context.Context) {
	if h.cancel != nil {
		return // already running
	}

	innerCtx, cancel := context.WithCancel(ctx)
	h.cancel = cancel

	h.wg.Add(1)
	go h.loop(innerCtx)
	slog.Info("health scheduler started", "interval", h.interval)
}

// Stop terminates the health scheduler.
func (h *HealthScheduler) Stop() {
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
		h.wg.Wait()
		slog.Info("health scheduler stopped")
	}
}

func (h *HealthScheduler) loop(ctx context.Context) {
	defer h.wg.Done()

	// Run once immediately
	h.runCheck(ctx)

	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.runCheck(ctx)
		}
	}
}

func (h *HealthScheduler) runCheck(ctx context.Context) {
	slog.Debug("running scheduled health check")

	snapshots := h.manager.Snapshot()
	for _, snap := range snapshots {
		// Probe each provider
		probeCtx, cancel := context.WithTimeout(ctx, h.timeout)
		result, err := h.manager.GetHealth(probeCtx, snap.ProviderID)
		cancel()

		if err != nil {
			slog.Warn("health check probe failed",
				"provider_id", snap.ProviderID, "error", err)
			continue
		}

		// Persist health status to DB
		if h.repo != nil {
			if err := h.repo.UpdateHealth(ctx, snap.ProviderID, result.Status); err != nil {
				slog.Warn("failed to persist health status",
					"provider_id", snap.ProviderID, "error", err)
			}
		}

		slog.Debug("health check complete",
			"provider_id", snap.ProviderID,
			"status", result.Status,
			"latency_ms", result.LatencyMs)
	}
}
