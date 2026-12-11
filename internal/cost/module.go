// Package cost 装配 Cost 模块：Token 计量、模型价格版本、Usage Ledger。
//
// 消费方（Application / Router / Dashboard）依赖 cost/interface。
package cost

import (
	"log/slog"
	"net/http"

	"github.com/modelflow/modelflow/internal/cost/handler"
	"github.com/modelflow/modelflow/internal/cost/repository"
	"github.com/modelflow/modelflow/internal/cost/service"
	"github.com/modelflow/modelflow/internal/database"
)

// Module 是完整装配后的 Cost 模块。
type Module struct {
	priceRepo  *repository.ModelPriceRepo
	ledgerRepo *repository.UsageLedgerRepo
	meter      *service.Meter
}

// New 创建 Cost 模块。
func New(db *database.DB) *Module {
	priceRepo := repository.NewModelPriceRepo(db)
	ledgerRepo := repository.NewUsageLedgerRepo(db)

	slog.Info("cost module initialized")
	return &Module{
		priceRepo:  priceRepo,
		ledgerRepo: ledgerRepo,
		meter:      service.NewMeter(priceRepo, ledgerRepo),
	}
}

// Meter 返回计量服务（实现 cost/interface.CostMeter）。
func (m *Module) Meter() *service.Meter { return m.meter }

// RegisterRoutes 注册 Cost 管理 API 路由。
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	h := handler.NewHandler(m.meter)

	mux.HandleFunc("GET /api/v1/models/{id}/prices", h.ListPrices)
	mux.HandleFunc("POST /api/v1/models/{id}/prices", h.CreatePrice)
	mux.HandleFunc("GET /api/v1/usage", h.ListUsage)
	mux.HandleFunc("GET /api/v1/usage/count", h.CountUsage)
	mux.HandleFunc("GET /api/v1/costs", h.GetCosts)
	mux.HandleFunc("GET /api/v1/costs/trend", h.Trend)

	slog.Info("cost management routes registered")
}
