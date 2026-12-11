// Package router wires together the Router module components.
//
// The Router is the pure decision layer of AUTO intelligent routing
// (Phase 07): it reads model registry, provider health/circuit snapshots,
// cost predictions and call statistics, then outputs a routing plan.
// It never calls Providers itself — the Application layer executes the plan.
package router

import (
	"fmt"
	"log/slog"
	"net/http"

	budgetiface "github.com/modelflow/modelflow/internal/budget/interface"
	costiface "github.com/modelflow/modelflow/internal/cost/interface"
	"github.com/modelflow/modelflow/internal/database"
	providerservice "github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/router/handler"
	iface "github.com/modelflow/modelflow/internal/router/interface"
	"github.com/modelflow/modelflow/internal/router/repository"
	"github.com/modelflow/modelflow/internal/router/service"
)

// Module is the fully assembled Router module.
type Module struct {
	svc        *service.RoutingService
	decisions  *repository.DecisionRepo
	strategies *repository.StrategyRepo
	privacy    *repository.PrivacyRepo
	versions   *repository.StrategyVersionRepo
	feedback   *repository.FeedbackRepo
}

// New creates the Router module. meter / budget / provMgr may be nil
// （对应约束自动降级为不检查）。
func New(db *database.DB, meter costiface.CostMeter, budget budgetiface.BudgetManager,
	provMgr *providerservice.ProviderManager,
) (*Module, error) {
	if db == nil {
		return nil, fmt.Errorf("router module requires a database")
	}

	models := repository.NewModelQueryRepo(db)
	strategies := repository.NewStrategyRepo(db)
	decisions := repository.NewDecisionRepo(db)
	stats := repository.NewStatsRepo(db)
	privacy := repository.NewPrivacyRepo(db)
	versions := repository.NewStrategyVersionRepo(db, strategies)
	feedback := repository.NewFeedbackRepo(db)

	var circuit service.CircuitSnapshot
	if provMgr != nil {
		circuit = provMgr
	}

	svc := service.NewRoutingService(models, strategies, decisions, stats, circuit, meter, budget)
	// P1-4：隐私硬约束默认关闭，由装配层按配置打开。
	svc.SetPrivacyPolicy(false, privacy)

	slog.Info("router module initialized")
	return &Module{svc: svc, decisions: decisions, strategies: strategies,
		privacy: privacy, versions: versions, feedback: feedback}, nil
}

// SetPrivacyEnforced 由装配层按 MOMELFLOW_FEATURE_PRIVACY_ENFORCED 打开/关闭 P1-4。
func (m *Module) SetPrivacyEnforced(enforced bool) {
	m.svc.SetPrivacyPolicy(enforced, m.privacy)
}

// SetComplexityCloud 由装配层按 MOMELFLOW_FEATURE_COMPLEXITY_CLOUD_* 打开复杂任务事前升云。
func (m *Module) SetComplexityCloud(enabled bool, scoreThreshold, minConfidence float64) {
	m.svc.SetComplexityCloud(enabled, scoreThreshold, minConfidence)
}

// Service returns the routing decision service (iface.Router implementation).
func (m *Module) Service() *service.RoutingService { return m.svc }

// Router returns the service as the consumer port interface.
func (m *Module) Router() iface.Router { return m.svc }

// RegisterRoutes wires Router management API routes onto an http.ServeMux.
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	h := handler.NewHandler(m.decisions, m.strategies, m.svc.InvalidateStrategyCache, m.privacy, m.versions, m.feedback)

	mux.Handle("GET /api/v1/routing/decisions", http.HandlerFunc(h.ListDecisions))
	mux.Handle("GET /api/v1/routing/decisions/count", http.HandlerFunc(h.CountDecisions))
	mux.Handle("GET /api/v1/routing/decisions/corrections", http.HandlerFunc(h.CorrectionRates))
	mux.Handle("POST /api/v1/routing/decisions/{id}/correction", http.HandlerFunc(h.SubmitCorrection))
	mux.Handle("GET /api/v1/routing/decisions/{id}", http.HandlerFunc(h.GetDecision))
	mux.Handle("GET /api/v1/routing/strategies", http.HandlerFunc(h.ListStrategies))
	mux.Handle("PUT /api/v1/routing/strategies/{id}", http.HandlerFunc(h.UpdateStrategy))
	mux.Handle("GET /api/v1/routing/strategies/{id}/versions", http.HandlerFunc(h.ListStrategyVersions))
	mux.Handle("POST /api/v1/routing/strategies/{id}/publish", http.HandlerFunc(h.PublishStrategy))
	mux.Handle("GET /api/v1/routing/privacy", http.HandlerFunc(h.GetPrivacy))
	mux.Handle("PUT /api/v1/routing/privacy", http.HandlerFunc(h.UpdatePrivacy))

	slog.Info("router management routes registered")
}
