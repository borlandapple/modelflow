// Package alert 装配成本/质量告警：规则管理、周期评估、Webhook 通知。
package alert

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelflow/modelflow/internal/alert/handler"
	"github.com/modelflow/modelflow/internal/alert/repository"
	asvc "github.com/modelflow/modelflow/internal/alert/service"
	atypes "github.com/modelflow/modelflow/internal/alert/types"
	"github.com/modelflow/modelflow/internal/config"
	"github.com/modelflow/modelflow/internal/database"
	ptypes "github.com/modelflow/modelflow/internal/provider/types"
	wtypes "github.com/modelflow/modelflow/internal/worker/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// Module 是完整装配后的告警模块。
type Module struct {
	repo      *repository.AlertRepo
	evaluator *asvc.Evaluator
	cfg       config.AlertConfig
	db        *database.DB
}

// New 创建告警模块。providers 由 ProviderManager.Snapshot 注入；
// emit 把告警事件包装入 Outbox（由 cmd/api 提供，nil = 只记录不通知）。
func New(db *database.DB, cfg config.AlertConfig, providers func() []ptypes.ProviderStatusSnapshot,
	emit func(ctx context.Context, eventType, tenantID, aggregateID, idempotency string, payload, taskPayload any) error) *Module {
	repo := repository.New(db)
	data := asvc.NewDBDataSource(db, providers)

	var emitter asvc.EventEmitter
	if emit != nil {
		emitter = asvc.NewAlertOutboxEmitter(emit)
	}
	evaluator := asvc.New(repo, data, emitter, cfg.EvalInterval)
	m := &Module{repo: repo, evaluator: evaluator, cfg: cfg, db: db}

	if cfg.Enabled && cfg.AutoSeedDefault {
		m.seedDefaults()
	}
	return m
}

// seedDefaults 幂等播种一组保守的默认规则（无 Webhook，只记录事件）。
// 用户可在管理页修改阈值或添加 Webhook。
func (m *Module) seedDefaults() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rules, err := m.repo.ListAllRules(ctx, "")
	if err != nil || len(rules) > 0 {
		return // 已有规则或查询失败都不覆盖
	}
	defaults := []atypes.Rule{
		{Name: "预算使用率 90%", Kind: atypes.KindBudgetThreshold, Threshold: 0.9,
			WindowMinutes: 60, CooldownMinutes: 60, Enabled: true, Webhooks: []string{}},
		{Name: "Provider 健康度下降", Kind: atypes.KindProviderHealth, Threshold: 1,
			WindowMinutes: 60, CooldownMinutes: 15, Enabled: true, Webhooks: []string{}},
		{Name: "路由误判率 >15%", Kind: atypes.KindRoutingMisjudge, Threshold: 0.15,
			WindowMinutes: 60, CooldownMinutes: 60, Enabled: true, Webhooks: []string{}},
	}
	for _, rule := range defaults {
		rule.ID = idgen.New()
		if err := m.repo.UpsertRule(ctx, &rule); err != nil {
			slog.Warn("seed default alert rule failed", "name", rule.Name, "error", err)
		}
	}
}

// Start 启动后台评估（仅启用时），随 parent ctx 取消而停止。
func (m *Module) Start(parent context.Context, platformTenant string) {
	if m.cfg.Enabled {
		m.evaluator.Start(parent, platformTenant)
	}
}

// Stop 停止评估。
func (m *Module) Stop() { m.evaluator.Stop() }

// RegisterRoutes 注册告警管理 API。
func (m *Module) RegisterRoutes(mux *http.ServeMux) {
	h := handler.NewHandler(m.repo, m.evaluator)
	mux.HandleFunc("GET /api/v1/alerts/rules", h.ListRules)
	mux.HandleFunc("POST /api/v1/alerts/rules", h.SaveRule)
	mux.HandleFunc("DELETE /api/v1/alerts/rules/{id}", h.DeleteRule)
	mux.HandleFunc("GET /api/v1/alerts/events", h.ListEvents)
	mux.HandleFunc("POST /api/v1/alerts/evaluate", h.EvaluateNow)
	slog.Info("alert management routes registered", "enabled", m.cfg.Enabled)
}

// WebhookSendFunc 把告警 Webhook 投递适配成 worker/handler.WebhookNotifier。
type WebhookSendFunc func(ctx, url string, body []byte) error

func (f WebhookSendFunc) Send(ctx, url string, body []byte) error { return f(ctx, url, body) }

// ToWebhookPayload 供 Worker handler 解析任务 payload 使用。
func ToWebhookPayload(raw []byte) (url string, body json.RawMessage, err error) {
	var p struct {
		URL  string          `json:"url"`
		Body json.RawMessage `json:"body"`
	}
	err = json.Unmarshal(raw, &p)
	return p.URL, p.Body, err
}

// TaskType 暴露给 Worker 注册。
const TaskType = wtypes.TaskNotifyWebhook
