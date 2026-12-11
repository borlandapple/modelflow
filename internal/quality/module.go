// Package quality wires together the Quality Engine module components.
//
// The Quality Engine evaluates model outputs (structure / rule-semantic / code compile)
// and returns an upgrade decision. It never calls Providers or the Router itself —
// the Application layer orchestrates upgrade attempts (Phase 08 README TASK-P08-006).
package quality

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/observability/tracing"
	"github.com/modelflow/modelflow/internal/quality/handler"
	qiface "github.com/modelflow/modelflow/internal/quality/interface"
	"github.com/modelflow/modelflow/internal/quality/repository"
	"github.com/modelflow/modelflow/internal/quality/service"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/validate"
)

// Module is the fully assembled Quality module.
type Module struct {
	svc      *service.QualityService
	results  *repository.QualityResultRepo
	history  *repository.ModelHistoryRepo
	profiles *repository.ProfileRepo
}

// New creates the Quality module. judge 可选（P1-1 LLM Judge，默认关闭）。
func New(db *database.DB, judges ...qiface.Judge) (*Module, error) {
	if db == nil {
		return nil, fmt.Errorf("quality module requires a database")
	}
	results := repository.NewQualityResultRepo(db)
	history := repository.NewModelHistoryRepo(db)
	profiles := repository.NewProfileRepo(db)
	svc := service.NewQualityService(results, 0, judges...)
	svc.UseProfiles(profiles)

	slog.Info("quality module initialized",
		"llm_judge_enabled", len(judges) > 0 && judges[0] != nil,
		"quality_profiles_enabled", true)
	return &Module{svc: svc, results: results, history: history, profiles: profiles}, nil
}

// UseProfileRefreshEmitter 注入画像刷新 Outbox 端口（P1-3）。
func (m *Module) UseProfileRefreshEmitter(e qiface.ProfileRefreshEmitter) {
	m.svc.UseProfileRefreshEmitter(e)
}

// UseSandbox 注入代码沙箱提交端口（P1-2）；只有 Feature.CodeSandbox=true 时由 cmd/api 调用。
func (m *Module) UseSandbox(sub qiface.SandboxSubmitter) { m.svc.UseSandbox(sub) }

// SetTracer 注入 OTel 追踪器（nil = 关闭），为 Quality 评估补模块内部子 span。
func (m *Module) SetTracer(t *tracing.Tracer) { m.svc.SetTracer(t) }

// Profiles 返回画像仓库（管理 API 与 Worker 复用）。
func (m *Module) Profiles() *repository.ProfileRepo { return m.profiles }

// Handlers 返回 Worker 任务处理器（P1-3 画像异步刷新）。
func (m *Module) Handlers() map[string]wtypes.Handler {
	return map[string]wtypes.Handler{
		wtypes.TaskQualityProfileRefresh: m.refreshProfile,
	}
}

type profileRefreshPayload struct {
	TenantID   string `json:"tenant_id"`
	ModelID    string `json:"model_id"`
	TaskType   string `json:"task_type"`
	Complexity string `json:"complexity"`
}

func (m *Module) refreshProfile(ctx context.Context, task *wtypes.Task) error {
	var in profileRefreshPayload
	if err := json.Unmarshal(task.Payload, &in); err != nil {
		return fmt.Errorf("decode profile refresh payload: %w", err)
	}
	if !validate.IsUUID(in.TenantID) || !validate.IsUUID(in.ModelID) {
		return fmt.Errorf("invalid tenant_id/model_id in profile refresh payload")
	}
	if in.TaskType == "" {
		in.TaskType = qtypes.TaskTypeGeneral
	}
	_, err := m.profiles.Refresh(ctx, in.TenantID, in.ModelID, in.TaskType, in.Complexity)
	return err
}

// Evaluator returns the quality evaluation service (qiface.QualityEvaluator).
func (m *Module) Evaluator() qiface.QualityEvaluator { return m.svc }

// Results returns the result repository (for handlers).
func (m *Module) Results() *repository.QualityResultRepo { return m.results }

// History returns the aggregation repo used to feed Router scoring (TASK-P08-007).
func (m *Module) History() *repository.ModelHistoryRepo { return m.history }

// RegisterRoutes wires Quality management API routes (TASK-P08-009).
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	h := handler.NewHandler(m.results, m.history, m.profiles)

	mux.Handle("GET /api/v1/quality/results", http.HandlerFunc(h.ListResults))
	mux.Handle("GET /api/v1/quality/results/count", http.HandlerFunc(h.CountResults))
	mux.Handle("GET /api/v1/quality/history", http.HandlerFunc(h.GetHistory))
	mux.Handle("GET /api/v1/quality/stats", http.HandlerFunc(h.GetStats))
	mux.Handle("GET /api/v1/quality/profiles", http.HandlerFunc(h.ListProfiles))
	mux.Handle("POST /api/v1/quality/profiles/refresh", http.HandlerFunc(h.RefreshProfile))
	mux.Handle("PUT /api/v1/quality/profiles/weights", http.HandlerFunc(h.UpdateProfileWeights))

	slog.Info("quality management routes registered")
}
