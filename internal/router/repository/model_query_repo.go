// Package repository 提供 Router 模块的数据访问。
package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelflow/modelflow/internal/database"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// ModelQueryRepo 从 model_registry（而非 Provider 实时接口）读取候选模型。
type ModelQueryRepo struct {
	db *database.DB
}

func NewModelQueryRepo(db *database.DB) *ModelQueryRepo {
	return &ModelQueryRepo{db: db}
}

// ListAll 返回启用且 active 的 chat 模型；tenantID 为空时返回全部租户。
func (r *ModelQueryRepo) ListAll(ctx context.Context, tenantID string) ([]rtypes.ModelCandidate, error) {
	query := `
		SELECT m.id::text, m.provider_id::text, m.external_model_id, m.display_name,
		       m.context_window, m.capabilities, p.health_status, p.provider_type
		FROM model_registry m
		JOIN provider_configs p ON p.id = m.provider_id
		WHERE m.enabled = true
		  AND m.status = 'active'
		  AND m.model_type = 'chat'
		  AND m.deleted_at IS NULL
		  AND p.enabled = true`
	args := []any{}
	if tenantID != "" {
		query += ` AND m.tenant_id::text = $1`
		args = append(args, tenantID)
	}
	query += ` ORDER BY m.display_name`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query model registry: %w", err)
	}
	defer rows.Close()

	var out []rtypes.ModelCandidate
	for rows.Next() {
		var (
			c            rtypes.ModelCandidate
			capsRaw      []byte
			healthStat   *string
			providerType string
		)
		if err := rows.Scan(&c.ModelID, &c.ProviderID, &c.ExternalModel, &c.DisplayName,
			&c.ContextWindow, &capsRaw, &healthStat, &providerType); err != nil {
			return nil, fmt.Errorf("scan model row: %w", err)
		}
		c.IsCloud = IsCloudProvider(providerType)
		c.Capabilities = parseCapabilities(capsRaw)
		if healthStat != nil {
			c.HealthStatus = *healthStat
		} else {
			c.HealthStatus = "unknown"
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model rows: %w", err)
	}
	return out, nil
}

// IsCloudProvider 按 provider_type 判断是否云端 Provider（P1-4）。
// ollama 为本地部署；openai/deepseek/openai_compatible 的数据离开本地边界，视为云端。
// 未知类型一律按云端处理（保守：宁可过滤也不泄露敏感 Prompt）。
func IsCloudProvider(providerType string) bool {
	switch providerType {
	case "ollama":
		return false
	case "openai", "deepseek", "openai_compatible":
		return true
	default:
		return true
	}
}

// parseCapabilities 解析 capabilities JSONB 字符串数组，容忍非字符串元素。
func parseCapabilities(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var arr []any
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	var caps []string
	for _, v := range arr {
		if s, ok := v.(string); ok {
			caps = append(caps, s)
		}
	}
	return caps
}
