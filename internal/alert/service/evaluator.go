// Package service 实现告警规则的周期评估与事件写入。
package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/modelflow/modelflow/internal/alert/repository"
	atypes "github.com/modelflow/modelflow/internal/alert/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// Evaluator 周期性评估告警规则。
type Evaluator struct {
	repo     *repository.AlertRepo
	data     DataSource
	emit     EventEmitter // 通知投递（nil = 只记录不通知）
	interval time.Duration
	mu       sync.Mutex
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// EventEmitter 把已触发的告警事件投递到外部（由 Outbox Emitter 实现）。
type EventEmitter interface {
	EmitAlert(ctx context.Context, event *atypes.Event, rule *atypes.Rule) error
}

func New(repo *repository.AlertRepo, data DataSource, emit EventEmitter, interval time.Duration) *Evaluator {
	if interval <= 0 {
		interval = time.Minute
	}
	return &Evaluator{repo: repo, data: data, emit: emit, interval: interval}
}

// Start 启动后台评估循环（非阻塞），启动即评估一次。
func (e *Evaluator) Start(parent context.Context, platformTenant string) {
	e.mu.Lock()
	if e.cancel != nil {
		e.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	e.cancel = cancel
	e.mu.Unlock()

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		ticker := time.NewTicker(e.interval)
		defer ticker.Stop()
		e.evaluateOnce(ctx, platformTenant)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				e.evaluateOnce(ctx, platformTenant)
			}
		}
	}()
	slog.Info("alert evaluator started", "interval", e.interval.String())
}

// Stop 停止评估循环并等待退出。
func (e *Evaluator) Stop() {
	e.mu.Lock()
	cancel := e.cancel
	e.cancel = nil
	e.mu.Unlock()
	if cancel != nil {
		cancel()
		e.wg.Wait()
	}
}

// EvaluateNow 同步执行一次评估（管理页手动触发与测试入口）。
func (e *Evaluator) EvaluateNow(ctx context.Context, tenantID string) (int, error) {
	return e.evaluateOnce(ctx, tenantID)
}

// evaluateOnce 拉取规则与数据，逐规则判定，返回本次触发数量。
func (e *Evaluator) evaluateOnce(ctx context.Context, tenantID string) (int, error) {
	if e.repo == nil || e.data == nil {
		return 0, nil
	}
	rules, err := e.repo.ListEnabledRules(ctx, tenantID)
	if err != nil {
		slog.Warn("alert list rules failed", "error", err)
		return 0, err
	}
	fired := 0
	for _, rule := range rules {
		events, err := e.evaluateRule(ctx, rule)
		if err != nil {
			slog.Warn("alert rule evaluation failed", "rule_id", rule.ID, "error", err)
			continue
		}
		for _, ev := range events {
			if err := e.repo.InsertEvent(ctx, ev); err != nil {
				slog.Warn("alert event insert failed", "rule_id", rule.ID, "error", err)
				continue
			}
			fired++
			if e.emit != nil {
				if err := e.emit.EmitAlert(ctx, ev, rule); err != nil {
					slog.Warn("alert notification emit failed", "event_id", ev.ID, "error", err)
				}
			}
			slog.Info("alert fired", "rule_id", rule.ID, "kind", ev.Kind,
				"severity", ev.Severity, "observed", ev.Observed, "threshold", ev.Threshold)
		}
	}
	return fired, nil
}

// evaluateRule 返回该规则本次应触发的事件列表（通常 0 或 1，预算类可多租户）。
func (e *Evaluator) evaluateRule(ctx context.Context, rule *atypes.Rule) ([]*atypes.Event, error) {
	now := time.Now()
	if last, err := e.repo.LastFiredAt(ctx, rule.ID, rule.TenantID); err == nil && last != nil {
		if now.Sub(*last) < time.Duration(rule.CooldownMinutes)*time.Minute {
			return nil, nil
		}
	}

	switch rule.Kind {
	case atypes.KindBudgetThreshold:
		return e.evalBudget(ctx, rule, now)
	case atypes.KindProviderHealth:
		return e.evalProviderHealth(rule, now)
	case atypes.KindCostSpike:
		return e.evalCostSpike(ctx, rule, now)
	case atypes.KindCacheHitAnomaly:
		return e.evalCacheHit(rule, now)
	case atypes.KindRoutingMisjudge:
		return e.evalRoutingMisjudge(rule, now)
	default:
		return nil, nil
	}
}

func (e *Evaluator) evalBudget(ctx context.Context, rule *atypes.Rule, now time.Time) ([]*atypes.Event, error) {
	budgets, err := e.data.Budgets(ctx)
	if err != nil {
		return nil, err
	}
	var out []*atypes.Event
	for _, b := range budgets {
		if rule.TenantID != "" && b.TenantID != rule.TenantID {
			continue
		}
		if b.MonthlyLimit <= 0 {
			continue
		}
		ratio := b.Used / b.MonthlyLimit
		if ratio < rule.Threshold {
			continue
		}
		severity := atypes.SeverityWarning
		if ratio >= 1 {
			severity = atypes.SeverityCritical
		}
		out = append(out, e.newEvent(rule, b.TenantID, severity, ratio,
			fmt.Sprintf("预算使用率 %.1f%% 超过阈值 %.1f%%", ratio*100, rule.Threshold*100),
			map[string]string{"tenant_id": b.TenantID, "status": b.Status}, now))
	}
	return out, nil
}

func (e *Evaluator) evalProviderHealth(rule *atypes.Rule, now time.Time) ([]*atypes.Event, error) {
	snapshots := e.data.Providers()
	var out []*atypes.Event
	worst := 0.0
	var worstProvider atypes.ProviderSnapshot
	for _, p := range snapshots {
		if rule.ProviderID != "" && p.ProviderID != rule.ProviderID {
			continue
		}
		bad := 0.0
		if !strings.EqualFold(p.Health, "healthy") || strings.EqualFold(p.Circuit, "OPEN") {
			bad = 1
		}
		if p.ConsecutiveFailures > 0 {
			bad = 1
		}
		if bad > worst {
			worst = bad
			worstProvider = p
		}
	}
	if worst >= rule.Threshold {
		out = append(out, e.newEvent(rule, "", atypes.SeverityCritical, worst,
			fmt.Sprintf("Provider %s 健康度下降：health=%s circuit=%s failures=%d",
				worstProvider.ProviderName, worstProvider.Health, worstProvider.Circuit,
				worstProvider.ConsecutiveFailures),
			map[string]string{
				"provider_id":   worstProvider.ProviderID,
				"provider_name": worstProvider.ProviderName,
				"health":        worstProvider.Health,
				"circuit":       worstProvider.Circuit,
			}, now))
	}
	return out, nil
}

func (e *Evaluator) evalCostSpike(ctx context.Context, rule *atypes.Rule, now time.Time) ([]*atypes.Event, error) {
	if rule.TenantID == "" {
		return nil, nil // 成本突增需要租户维度，系统级规则跳过
	}
	cost, err := e.data.CostInWindow(ctx, rule.TenantID, rule.WindowMinutes)
	if err != nil {
		return nil, err
	}
	// 阈值语义：成本超过阈值金额即告警。倍数比较留给上层数据实现。
	if cost >= rule.Threshold && cost > 0 {
		return []*atypes.Event{e.newEvent(rule, rule.TenantID, atypes.SeverityWarning, cost,
			fmt.Sprintf("最近 %d 分钟成本 %.4f 超过阈值 %.4f", rule.WindowMinutes, cost, rule.Threshold),
			map[string]string{"tenant_id": rule.TenantID, "window_minutes": fmt.Sprint(rule.WindowMinutes)}, now)}, nil
	}
	return nil, nil
}

func (e *Evaluator) evalCacheHit(rule *atypes.Rule, now time.Time) ([]*atypes.Event, error) {
	ratio, ok := e.data.CacheHitRatio()
	if !ok || ratio >= rule.Threshold {
		return nil, nil
	}
	return []*atypes.Event{e.newEvent(rule, "", atypes.SeverityWarning, ratio,
		fmt.Sprintf("缓存命中率 %.1f%% 低于阈值 %.1f%%", ratio*100, rule.Threshold*100),
		map[string]string{"scope": "process"}, now)}, nil
}

func (e *Evaluator) evalRoutingMisjudge(rule *atypes.Rule, now time.Time) ([]*atypes.Event, error) {
	ratio, ok := e.data.RoutingMisjudgeRatio()
	if !ok || ratio <= rule.Threshold {
		return nil, nil
	}
	return []*atypes.Event{e.newEvent(rule, "", atypes.SeverityWarning, ratio,
		fmt.Sprintf("路由误判率 %.1f%% 高于阈值 %.1f%%", ratio*100, rule.Threshold*100),
		map[string]string{"scope": "process"}, now)}, nil
}

func (e *Evaluator) newEvent(rule *atypes.Rule, tenantID string, severity atypes.Severity,
	observed float64, message string, dims map[string]string, now time.Time) *atypes.Event {
	return &atypes.Event{
		ID:         idgen.New(),
		RuleID:     rule.ID,
		TenantID:   tenantID,
		Kind:       rule.Kind,
		Severity:   severity,
		Observed:   observed,
		Threshold:  rule.Threshold,
		Dimensions: dims,
		Message:    message,
		FiredAt:    now,
	}
}
