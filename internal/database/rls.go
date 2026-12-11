// Package database — RLS 租户上下文工具。
//
// 与 migrations/0021_rls_tenant_isolation.up.sql 配套：
//   - GUC app.current_tenant_id：事务级租户上下文（SET LOCAL，绝不跨事务持久）
//   - GUC app.rls_platform：平台管理员显式跨租户开关（默认 off）
//
// 重要：当前应用使用 modelflow 账号（SUPERUSER + BYPASSRLS + 表 owner），
// PostgreSQL 不对其应用 RLS —— 本工具是为切换到非特权账号（mf_app）做准备，
// 同时让需要显式事务上下文的仓库现在就能以统一方式传递租户信息。
package database

import (
	"context"
	"database/sql"
	"fmt"
)

type rlsCtxKey string

const (
	ctxKeyTenantID    rlsCtxKey = "rls_tenant_id"
	ctxKeyPlatformRLS rlsCtxKey = "rls_platform_scope"
)

// WithTenant 把租户 ID 注入 context（供后续 BeginTenantTx 使用）。
// 传空串等价于不设置（RLS 默认拒绝）。
func WithTenant(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, ctxKeyTenantID, tenantID)
}

// TenantFromContext 取出租户 ID，未设置返回空串。
func TenantFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyTenantID).(string)
	return v
}

// WithPlatformScope 标记当前操作为平台级跨租户访问（必须已完成 RBAC 校验）。
func WithPlatformScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxKeyPlatformRLS, true)
}

// PlatformScopeFromContext 是否为平台级访问。
func PlatformScopeFromContext(ctx context.Context) bool {
	v, _ := ctx.Value(ctxKeyPlatformRLS).(bool)
	return v
}

// BeginTenantTx 开启事务并在首条语句设置 RLS 上下文（SET LOCAL，事务结束自动失效）。
// 返回的事务必须调用方 Commit/Rollback；上下文随事务关闭而清除，不会泄漏到连接池其他请求。
//
// 用法：
//
//	ctx = database.WithTenant(ctx, tenantID)
//	tx, err := db.BeginTenantTx(ctx)
//	defer tx.Rollback()
//	// ... tx.QueryContext(ctx, ...) —— 自动受 RLS 隔离
//	return tx.Commit()
func (db *DB) BeginTenantTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	tx, err := db.DB.BeginTx(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("begin tenant tx: %w", err)
	}

	tenantID := TenantFromContext(ctx)
	if tenantID == "" && !PlatformScopeFromContext(ctx) {
		// 无上下文：显式设为空，确保不会被连接池中前一个请求的上下文污染。
		if _, err := tx.ExecContext(ctx, `SELECT set_config('app.current_tenant_id', '', true)`); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("clear rls tenant context: %w", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `SELECT set_config('app.current_tenant_id', $1, true)`, tenantID); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("set rls tenant context: %w", err)
		}
	}

	if PlatformScopeFromContext(ctx) {
		if _, err := tx.ExecContext(ctx, `SELECT set_config('app.rls_platform', 'on', true)`); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("set rls platform scope: %w", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `SELECT set_config('app.rls_platform', 'off', true)`); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("clear rls platform scope: %w", err)
		}
	}

	return tx, nil
}

// SetTenantOnConn 在单条查询前的连接上设置事务级上下文（供不开启显式事务的仓库使用）。
// 必须传入 *sql.Tx 或独占的 *sql.Conn，禁止在 *sql.DB 上调用（连接池不保证同一连接）。
func SetTenantOnConn(ctx context.Context, exec interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}) error {
	tenantID := TenantFromContext(ctx)
	scope := "off"
	if PlatformScopeFromContext(ctx) {
		scope = "on"
	}
	if _, err := exec.ExecContext(ctx, `SELECT set_config('app.current_tenant_id', $1, true)`, tenantID); err != nil {
		return fmt.Errorf("set rls tenant context: %w", err)
	}
	if _, err := exec.ExecContext(ctx, `SELECT set_config('app.rls_platform', $1, true)`, scope); err != nil {
		return fmt.Errorf("set rls platform scope: %w", err)
	}
	return nil
}
