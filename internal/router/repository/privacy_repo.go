package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/modelflow/modelflow/internal/database"
)

// PrivacyRepo 读写 routing_privacy_settings（P1-4）。
type PrivacyRepo struct {
	db *database.DB
}

func NewPrivacyRepo(db *database.DB) *PrivacyRepo {
	return &PrivacyRepo{db: db}
}

// AllowCloud 返回租户是否允许云端 Provider 参与路由。
// 无配置行（含迁移未应用）时返回 true，保持既有路由行为不被默认切断。
func (r *PrivacyRepo) AllowCloud(ctx context.Context, tenantID string) bool {
	if tenantID == "" || r.db == nil {
		return true
	}
	var allow bool
	err := r.db.QueryRowContext(ctx,
		`SELECT allow_cloud FROM routing_privacy_settings WHERE tenant_id::text = $1`,
		tenantID).Scan(&allow)
	if errors.Is(err, sql.ErrNoRows) {
		return true
	}
	if err != nil {
		// 隐私策略读取失败时采用保守默认（true = 不改变既有路由），并交由调用方记日志。
		return true
	}
	return allow
}

// PrivacySettings 是管理端展示/编辑的租户隐私配置。
type PrivacySettings struct {
	TenantID  string `json:"tenant_id"`
	AllowCloud bool  `json:"allow_cloud"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// Get 返回配置；不存在时返回默认 allow_cloud=true 的虚拟行。
func (r *PrivacyRepo) Get(ctx context.Context, tenantID string) (*PrivacySettings, error) {
	var s PrivacySettings
	err := r.db.QueryRowContext(ctx,
		`SELECT tenant_id::text, allow_cloud, to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		 FROM routing_privacy_settings WHERE tenant_id::text = $1`,
		tenantID).Scan(&s.TenantID, &s.AllowCloud, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return &PrivacySettings{TenantID: tenantID, AllowCloud: true}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query privacy settings: %w", err)
	}
	return &s, nil
}

// Upsert 设置租户的 allow_cloud 开关。
func (r *PrivacyRepo) Upsert(ctx context.Context, tenantID string, allowCloud bool) (*PrivacySettings, error) {
	var s PrivacySettings
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO routing_privacy_settings (tenant_id, allow_cloud, updated_at)
		VALUES ($1::uuid, $2, NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET allow_cloud = $2, updated_at = NOW()
		RETURNING tenant_id::text, allow_cloud,
		          to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"')`,
		tenantID, allowCloud).Scan(&s.TenantID, &s.AllowCloud, &s.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("upsert privacy settings: %w", err)
	}
	return &s, nil
}
