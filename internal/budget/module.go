// Package budget 装配 Budget 模块：预算账户、原子预留与结算。
//
// 消费方（Application）依赖 budget/interface。
package budget

import (
	"log/slog"
	"net/http"

	"github.com/modelflow/modelflow/internal/budget/handler"
	"github.com/modelflow/modelflow/internal/budget/repository"
	"github.com/modelflow/modelflow/internal/budget/service"
	"github.com/modelflow/modelflow/internal/database"
)

// Module 是完整装配后的 Budget 模块。
type Module struct {
	repo *repository.BudgetRepo
	svc  *service.BudgetService
}

// New 创建 Budget 模块。
func New(db *database.DB) *Module {
	repo := repository.NewBudgetRepo(db)
	reservationRepo := repository.NewReservationRepo(db)

	slog.Info("budget module initialized")
	return &Module{
		repo: repo,
		svc:  service.NewBudgetService(repo, reservationRepo),
	}
}

// Service 返回预算服务（实现 budget/interface.BudgetManager）。
func (m *Module) Service() *service.BudgetService { return m.svc }

// RegisterRoutes 注册 Budget 管理 API 路由。
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	h := handler.NewHandler(m.svc)

	mux.HandleFunc("GET /api/v1/budget", h.Get)
	mux.HandleFunc("PUT /api/v1/budget", h.UpdateLimit)

	slog.Info("budget management routes registered")
}
