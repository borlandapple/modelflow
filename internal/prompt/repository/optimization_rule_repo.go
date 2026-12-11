package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/prompt/types"
)

// RuleConfigKey 是 system_configs 中规则配置的键名基础。按租户追加后缀。
const RuleConfigKey = "prompt.optimization.rules"

// RuleConfigKeyFor 返回租户对应的键（tenantID 为空则返回全局键，便于无租户调用）。
func RuleConfigKeyFor(tenantID string) string {
	if tenantID == "" {
		return RuleConfigKey
	}
	return RuleConfigKey + ":" + tenantID
}

// OptimizationRuleRepo 读写规则优化配置（system_configs，tenant 隔离）。
type OptimizationRuleRepo struct {
	db *database.DB
}

// NewOptimizationRuleRepo 创建规则配置仓库。
func NewOptimizationRuleRepo(db *database.DB) *OptimizationRuleRepo {
	return &OptimizationRuleRepo{db: db}
}

// Load 读取规则配置：优先 tenant 键 → 回退全局键 → 默认配置。
// tenantID 空时只查全局键。
func (r *OptimizationRuleRepo) Load(ctx context.Context, tenantID string) (types.RuleConfig, error) {
	cfg := types.DefaultRuleConfig()
	if r == nil || r.db == nil {
		return cfg, nil
	}

	keys := []string{RuleConfigKeyFor(tenantID)}
	if tenantID != "" {
		keys = append(keys, RuleConfigKey) // 全局兜底
	}
	const query = `SELECT config_value FROM system_configs WHERE config_key = $1`
	for _, key := range keys {
		var raw []byte
		err := r.db.QueryRowContext(ctx, query, key).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return cfg, fmt.Errorf("load prompt rule config: %w", err)
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			// 损坏的 JSON 视为不存在，继续尝试下一候选
			continue
		}
		return cfg.WithDefaults(), nil
	}
	return cfg, nil
}

// Save 将规则配置写入 tenant 键（UPSERT），并自动补齐版本字段。
// 返回值是实际落库的配置（含补齐的默认字段与递增后的 version）。
func (r *OptimizationRuleRepo) Save(ctx context.Context, tenantID string, cfg types.RuleConfig) (types.RuleConfig, error) {
	if r == nil || r.db == nil {
		return cfg, errors.New("rule repo unavailable")
	}
	// 版本管理：客户端可带任意版本号；为空时自动生成递增版本（毫秒时间戳）。
	if cfg.Version == "" {
		cfg.Version = fmt.Sprintf("rule-v-%d", time.Now().UnixMilli())
	}
	cfg.UpdatedAt = time.Now()

	raw, err := json.Marshal(cfg)
	if err != nil {
		return cfg, fmt.Errorf("marshal rule config: %w", err)
	}

	key := RuleConfigKeyFor(tenantID)
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO system_configs (config_key, config_value, description, updated_at)
		VALUES ($1, $2::jsonb, 'Prompt optimization rule config (tenant-scoped)', NOW())
		ON CONFLICT (config_key) DO UPDATE
		SET config_value = $2::jsonb, updated_at = NOW()`, key, raw)
	if err != nil {
		return cfg, fmt.Errorf("save prompt rule config: %w", err)
	}
	return cfg, nil
}
