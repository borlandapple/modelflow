// Package audit wires the audit log module (write + query APIs).
package audit

import (
	"log/slog"
	"net/http"

	gwid "github.com/modelflow/modelflow/internal/gateway/interface"

	"github.com/modelflow/modelflow/internal/audit/handler"
	"github.com/modelflow/modelflow/internal/audit/repository"
	"github.com/modelflow/modelflow/internal/audit/service"
	"github.com/modelflow/modelflow/internal/database"
)

// Module is the fully assembled Audit module.
type Module struct {
	svc     *service.Service
	handler *handler.Handler
}

// New creates the Audit module.
func New(db *database.DB) *Module {
	repo := repository.NewRepo(db)
	svc := service.New(repo)
	slog.Info("audit module initialized")
	return &Module{svc: svc, handler: handler.NewHandler(svc)}
}

// Writer 返回审计写入端口，供网关中间件注入。
func (m *Module) Writer() service.Writer { return m.svc }

// DenialAuditor 返回认证拒绝审计端口（实现 gateway/interface.DenialAuditor）。
func (m *Module) DenialAuditor() gwid.DenialAuditor { return m.svc }

// RegisterRoutes wires read-only audit APIs onto the shared mux.
// RBAC 由 gateway authzTable 统一强制（audit:read）。
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/audit/logs", http.HandlerFunc(m.handler.List))
	mux.Handle("GET /api/v1/audit/logs/{id}", http.HandlerFunc(m.handler.Detail))
	mux.Handle("GET /api/v1/audit/stats", http.HandlerFunc(m.handler.Stats))
	mux.Handle("POST /api/v1/audit/export", http.HandlerFunc(m.handler.Export))
	slog.Info("audit routes registered")
}
