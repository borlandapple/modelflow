// Package repository 持久化告警规则与事件。
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	atypes "github.com/modelflow/modelflow/internal/alert/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// AlertRepo 是告警规则/事件的仓储。
type AlertRepo struct {
	db *database.DB
}

func New(db *database.DB) *AlertRepo { return &AlertRepo{db: db} }

// --- 规则 ---

const ruleCols = `id::text, COALESCE(tenant_id::text, ''), name, kind, threshold,
	window_minutes, cooldown_minutes, webhooks, enabled,
	COALESCE(provider_id::text, ''), COALESCE(model_id::text, ''), COALESCE(note, ''),
	created_at, updated_at`

type ruleRow struct {
	atypes.Rule
	webhooksJSON []byte
}

func scanRule(rows *sql.Rows) (*atypes.Rule, error) {
	var row ruleRow
	if err := rows.Scan(
		&row.ID, &row.TenantID, &row.Name, &row.Kind, &row.Threshold,
		&row.WindowMinutes, &row.CooldownMinutes, &row.webhooksJSON, &row.Enabled,
		&row.ProviderID, &row.ModelID, &row.Note, &row.CreatedAt, &row.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(row.webhooksJSON) > 0 {
		_ = json.Unmarshal(row.webhooksJSON, &row.Webhooks)
	}
	return &row.Rule, nil
}

// ListEnabledRules 返回所有启用的规则（系统级 + 指定租户）。
func (r *AlertRepo) ListEnabledRules(ctx context.Context, tenantID string) ([]*atypes.Rule, error) {
	query := `SELECT ` + ruleCols + ` FROM alert_rules
		WHERE enabled = true AND (tenant_id IS NULL OR tenant_id = $1::uuid)
		ORDER BY kind, name`
	rows, err := r.db.QueryContext(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list alert rules: %w", err)
	}
	defer rows.Close()
	var out []*atypes.Rule
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("scan alert rule: %w", err)
		}
		out = append(out, rule)
	}
	return out, rows.Err()
}

// ListAllRules 返回全部规则（管理页），支持租户过滤。
func (r *AlertRepo) ListAllRules(ctx context.Context, tenantID string) ([]*atypes.Rule, error) {
	query := `SELECT ` + ruleCols + ` FROM alert_rules WHERE ($1 = '' OR tenant_id = $1::uuid)
		ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list all alert rules: %w", err)
	}
	defer rows.Close()
	var out []*atypes.Rule
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("scan alert rule: %w", err)
		}
		out = append(out, rule)
	}
	return out, rows.Err()
}

// UpsertRule 创建或更新规则。
func (r *AlertRepo) UpsertRule(ctx context.Context, rule *atypes.Rule) error {
	if rule.ID == "" {
		rule.ID = idgen.New()
	}
	webhooks, err := json.Marshal(rule.Webhooks)
	if err != nil {
		return fmt.Errorf("marshal webhooks: %w", err)
	}
	const query = `
		INSERT INTO alert_rules (
			id, tenant_id, name, kind, threshold, window_minutes, cooldown_minutes,
			webhooks, enabled, provider_id, model_id, note, created_at, updated_at
		) VALUES (
			$1::uuid, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7,
			$8::jsonb, $9, NULLIF($10, '')::uuid, NULLIF($11, '')::uuid, $12, $13, $14
		)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name, kind = EXCLUDED.kind, threshold = EXCLUDED.threshold,
			window_minutes = EXCLUDED.window_minutes, cooldown_minutes = EXCLUDED.cooldown_minutes,
			webhooks = EXCLUDED.webhooks, enabled = EXCLUDED.enabled,
			provider_id = EXCLUDED.provider_id, model_id = EXCLUDED.model_id,
			note = EXCLUDED.note, updated_at = EXCLUDED.updated_at`
	now := time.Now()
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now
	}
	rule.UpdatedAt = now
	_, err = r.db.ExecContext(ctx, query,
		rule.ID, rule.TenantID, rule.Name, string(rule.Kind), rule.Threshold,
		rule.WindowMinutes, rule.CooldownMinutes, string(webhooks), rule.Enabled,
		rule.ProviderID, rule.ModelID, rule.Note, rule.CreatedAt, rule.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert alert rule: %w", err)
	}
	return nil
}

// RuleOwner 返回规则所属租户；系统级规则返回空串。不存在时 ok=false。
func (r *AlertRepo) RuleOwner(ctx context.Context, id string) (tenantID string, ok bool, err error) {
	err = r.db.QueryRowContext(ctx,
		`SELECT COALESCE(tenant_id::text, '') FROM alert_rules WHERE id = $1::uuid`, id).Scan(&tenantID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get alert rule owner: %w", err)
	}
	return tenantID, true, nil
}

// DeleteRule 删除规则，带租户归属条件防止跨租户删除。
func (r *AlertRepo) DeleteRule(ctx context.Context, id, tenantID string) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM alert_rules WHERE id = $1::uuid AND tenant_id = $2::uuid`, id, tenantID)
	if err != nil {
		return fmt.Errorf("delete alert rule: %w", err)
	}
	return nil
}

// --- 事件 ---

// InsertEvent 写入一条告警事件。
func (r *AlertRepo) InsertEvent(ctx context.Context, e *atypes.Event) error {
	if e.ID == "" {
		e.ID = idgen.New()
	}
	if e.FiredAt.IsZero() {
		e.FiredAt = time.Now()
	}
	dims, err := json.Marshal(e.Dimensions)
	if err != nil {
		return fmt.Errorf("marshal dimensions: %w", err)
	}
	const query = `
		INSERT INTO alert_events (
			id, rule_id, tenant_id, kind, severity, observed, threshold,
			dimensions, message, fired_at
		) VALUES (
			$1::uuid, $2::uuid, NULLIF($3, '')::uuid, $4, $5, $6, $7,
			$8::jsonb, $9, $10
		)`
	_, err = r.db.ExecContext(ctx, query,
		e.ID, e.RuleID, e.TenantID, string(e.Kind), string(e.Severity),
		e.Observed, e.Threshold, string(dims), e.Message, e.FiredAt)
	if err != nil {
		return fmt.Errorf("insert alert event: %w", err)
	}
	return nil
}

// LastFiredAt 返回某规则在某租户维度上最近一次触发时间（冷却判定）。
func (r *AlertRepo) LastFiredAt(ctx context.Context, ruleID, tenantID string) (*time.Time, error) {
	var t *time.Time
	err := r.db.QueryRowContext(ctx, `
		SELECT MAX(fired_at) FROM alert_events
		WHERE rule_id = $1::uuid AND COALESCE(tenant_id::text, '') = $2`, ruleID, tenantID).Scan(&t)
	if err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("query last fired: %w", err)
	}
	return t, nil
}

// ListEvents 按过滤条件查询告警事件。
func (r *AlertRepo) ListEvents(ctx context.Context, f atypes.EventFilter) ([]*atypes.Event, error) {
	conds := []string{"1=1"}
	args := []any{}
	i := 1
	add := func(cond string, val any) {
		conds = append(conds, strings.ReplaceAll(cond, "$?", fmt.Sprintf("$%d", i)))
		args = append(args, val)
		i++
	}
	if f.TenantID != "" {
		add("tenant_id = $?::uuid", f.TenantID)
	}
	if f.RuleID != "" {
		add("rule_id = $?::uuid", f.RuleID)
	}
	if f.Kind != "" {
		add("kind = $?", string(f.Kind))
	}
	if f.From != nil {
		add("fired_at >= $?", *f.From)
	}
	if f.To != nil {
		add("fired_at <= $?", *f.To)
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	query := `SELECT id::text, rule_id::text, COALESCE(tenant_id::text, ''), kind, severity,
		observed, threshold, dimensions, message, fired_at
		FROM alert_events WHERE ` + strings.Join(conds, " AND ") +
		` ORDER BY fired_at DESC LIMIT ` + fmt.Sprintf("%d", limit) + ` OFFSET ` + fmt.Sprintf("%d", f.Offset)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list alert events: %w", err)
	}
	defer rows.Close()
	var out []*atypes.Event
	for rows.Next() {
		e := &atypes.Event{}
		var dims []byte
		if err := rows.Scan(&e.ID, &e.RuleID, &e.TenantID, &e.Kind, &e.Severity,
			&e.Observed, &e.Threshold, &dims, &e.Message, &e.FiredAt); err != nil {
			return nil, fmt.Errorf("scan alert event: %w", err)
		}
		if len(dims) > 0 {
			_ = json.Unmarshal(dims, &e.Dimensions)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
