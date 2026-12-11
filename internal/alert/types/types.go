// Package types 定义成本/质量告警的领域类型。
package types

import "time"

// RuleKind 是告警规则类型。
type RuleKind string

const (
	KindBudgetThreshold RuleKind = "budget_threshold"
	KindCostSpike       RuleKind = "cost_spike"
	KindProviderHealth  RuleKind = "provider_health"
	KindCacheHitAnomaly RuleKind = "cache_hit_anomaly"
	KindRoutingMisjudge RuleKind = "routing_misjudgement"
)

func (k RuleKind) Valid() bool {
	switch k {
	case KindBudgetThreshold, KindCostSpike, KindProviderHealth,
		KindCacheHitAnomaly, KindRoutingMisjudge:
		return true
	}
	return false
}

// Severity 是告警级别。
type Severity string

const (
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

// Rule 是一条告警规则。TenantID 为空表示系统级（对所有租户生效）。
type Rule struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id,omitempty"`
	Name            string    `json:"name"`
	Kind            RuleKind  `json:"kind"`
	Threshold       float64   `json:"threshold"`
	WindowMinutes   int       `json:"window_minutes"`
	CooldownMinutes int       `json:"cooldown_minutes"`
	Webhooks        []string  `json:"webhooks"`
	Enabled         bool      `json:"enabled"`
	ProviderID      string    `json:"provider_id,omitempty"`
	ModelID         string    `json:"model_id,omitempty"`
	Note            string    `json:"note,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Event 是一次告警触发事件。
type Event struct {
	ID         string            `json:"id"`
	RuleID     string            `json:"rule_id"`
	TenantID   string            `json:"tenant_id,omitempty"`
	Kind       RuleKind          `json:"kind"`
	Severity   Severity          `json:"severity"`
	Observed   float64           `json:"observed"`
	Threshold  float64           `json:"threshold"`
	Dimensions map[string]string `json:"dimensions,omitempty"`
	Message    string            `json:"message"`
	FiredAt    time.Time         `json:"fired_at"`
}

// EventFilter 用于查询告警事件。
type EventFilter struct {
	TenantID      string
	RuleID        string
	Kind          RuleKind
	From, To      *time.Time
	Limit, Offset int
}

// WebhookPayload 是投递到外部 Webhook 的 JSON body。
type WebhookPayload struct {
	Event      string            `json:"event"` // "alert.fired"
	RuleID     string            `json:"rule_id"`
	RuleName   string            `json:"rule_name"`
	Kind       string            `json:"kind"`
	Severity   string            `json:"severity"`
	TenantID   string            `json:"tenant_id,omitempty"`
	Observed   float64           `json:"observed"`
	Threshold  float64           `json:"threshold"`
	Message    string            `json:"message"`
	Dimensions map[string]string `json:"dimensions,omitempty"`
	FiredAt    string            `json:"fired_at"`
}

// BudgetSnapshot 是预算账户在告警评估时刻的快照（由外部注入）。
type BudgetSnapshot struct {
	TenantID       string
	MonthlyLimit   float64
	CurrentBalance float64
	Used           float64 // 已消费 = monthly_limit - current_balance
	Status         string
}

// ProviderSnapshot 是 Provider 健康快照（由外部注入）。
type ProviderSnapshot struct {
	ProviderID          string
	ProviderName        string
	Health              string
	Circuit             string
	ConsecutiveFailures int
}

// CostWindow 是一个时间窗内的成本观测（由外部注入）。
type CostWindow struct {
	TenantID   string
	ProviderID string
	ModelID    string
	Cost       float64
}
