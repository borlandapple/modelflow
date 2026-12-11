package database_test

import (
	"context"
	"os"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
)

// 本文件验证 migrations/0021_rls_tenant_isolation.up.sql 的策略真实生效。
// 注意：应用账号 modelflow 是 SUPERUSER + BYPASSRLS，RLS 不对其生效；
// 因此测试通过 SET ROLE mf_app（非特权角色）模拟受 RLS 约束的直连查询。

func rlsTestDB(t *testing.T) *database.DB {
	t.Helper()
	cfg := database.Config{
		Host:     getenv("MOMELFLOW_DATABASE_HOST", "localhost"),
		Port:     5432,
		Name:     getenv("MOMELFLOW_DATABASE_NAME", "modelflow"),
		User:     getenv("MOMELFLOW_DATABASE_USER", "modelflow"),
		Password: getenv("MOMELFLOW_DATABASE_PASSWORD", "modelflow"),
		SSLMode:  "disable",
	}
	db, err := database.New(cfg)
	if err != nil {
		t.Skipf("PostgreSQL 不可用，跳过 RLS 集成测试: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

const (
	tenantA = "00000000-0000-0000-0000-000000000001"
	tenantB = "aaaaaaaa-0000-0000-0000-000000000001"
)

func TestRLSDefaultDenyWithoutTenant(t *testing.T) {
	db := rlsTestDB(t)
	ctx := context.Background()

	// 无租户上下文：mf_app 看不到任何 iam_users 行。
	var count int
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET ROLE mf_app`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `RESET ROLE`) }()

	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM iam_users`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("无租户上下文应返回 0 行，实际 %d", count)
	}
}

func TestRLSTenantIsolationAndPlatformScope(t *testing.T) {
	db := rlsTestDB(t)
	ctx := context.Background()

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET ROLE mf_app`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `RESET ROLE`) }()

	// 设置租户 A：只能看到 A 的用户。
	if _, err := conn.ExecContext(ctx, `SET app.current_tenant_id = '`+tenantA+`'`); err != nil {
		t.Fatal(err)
	}
	var countA int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM iam_users`).Scan(&countA); err != nil {
		t.Fatal(err)
	}
	if countA == 0 {
		t.Fatal("租户 A 应有用户")
	}

	// 切换到租户 B：应看到 B 的用户（与 A 不同，且 B 确实有 1 个用户）。
	if _, err := conn.ExecContext(ctx, `SET app.current_tenant_id = '`+tenantB+`'`); err != nil {
		t.Fatal(err)
	}
	var countB int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM iam_users`).Scan(&countB); err != nil {
		t.Fatal(err)
	}
	if countB != 1 {
		t.Errorf("租户 B 应恰好 1 个用户，实际 %d", countB)
	}

	// 平台作用域：可见全部。
	if _, err := conn.ExecContext(ctx, `SET app.rls_platform = on`); err != nil {
		t.Fatal(err)
	}
	var total int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM iam_users`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total <= countA+countB {
		t.Errorf("平台作用域应见全部用户（>%d），实际 %d", countA+countB, total)
	}
	if _, err := conn.ExecContext(ctx, `RESET app.rls_platform`); err != nil {
		t.Fatal(err)
	}
}

func TestRLSWriteCheckCrossTenantRejected(t *testing.T) {
	db := rlsTestDB(t)
	ctx := context.Background()

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET ROLE mf_app`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `RESET ROLE`) }()

	if _, err := conn.ExecContext(ctx, `SET app.current_tenant_id = '`+tenantA+`'`); err != nil {
		t.Fatal(err)
	}

	// 尝试以租户 A 身份写入租户 B 的 Provider：WITH CHECK 必须拒绝。
	_, err = conn.ExecContext(ctx, `
		INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, enabled)
		VALUES (gen_random_uuid(), $1, 'rls-cross-tenant-probe', 'openai', 'http://probe', false)
	`, tenantB)
	if err == nil {
		t.Fatal("跨租户写入应被 RLS WITH CHECK 拒绝")
	}

	// 已清理：被拒绝的 INSERT 未落库。
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM provider_configs WHERE name='rls-cross-tenant-probe'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("跨租户探针数据不应落库，实际 %d", n)
	}
}

func TestRLSSystemRowsVisibleToTenant(t *testing.T) {
	db := rlsTestDB(t)
	ctx := context.Background()

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET ROLE mf_app`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `RESET ROLE`) }()

	if _, err := conn.ExecContext(ctx, `SET app.current_tenant_id = '`+tenantA+`'`); err != nil {
		t.Fatal(err)
	}

	// iam_roles 的内置角色 tenant_id IS NULL，按设计应对租户可见。
	var systemRoles int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM iam_roles WHERE tenant_id IS NULL`).Scan(&systemRoles); err != nil {
		t.Fatal(err)
	}
	if systemRoles == 0 {
		t.Error("系统级内置角色（tenant_id IS NULL）应对租户可见")
	}
}

func TestBeginTenantTxSetsContextAndResets(t *testing.T) {
	db := rlsTestDB(t)
	ctx := context.Background()

	ctx = database.WithTenant(ctx, tenantA)
	tx, err := db.BeginTenantTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	var got string
	if err := tx.QueryRowContext(ctx, `SELECT current_setting('app.current_tenant_id', true)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != tenantA {
		t.Errorf("事务内租户上下文 = %q，期望 %q", got, tenantA)
	}

	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// 新事务不带 context：必须为空（清理生效，无连接池上下文泄漏）。
	ctx2 := context.Background()
	tx2, err := db.BeginTenantTx(ctx2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx2.Rollback() }()
	if err := tx2.QueryRowContext(ctx2, `SELECT current_setting('app.current_tenant_id', true)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("无上下文事务应清空 GUC，实际 %q（疑似上下文泄漏）", got)
	}
}

// F2-15：0022/0023/0024/0031 新增的 RLS 表必须真实生效。
// 策略：无租户上下文的 mf_app 看不到任何行；平台作用域可见（表非空时）。
func TestRLSNewTablesDefaultDenyAndPlatformVisible(t *testing.T) {
	db := rlsTestDB(t)
	ctx := context.Background()

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET ROLE mf_app`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `RESET ROLE`) }()

	// 明确清空可能残留的上下文/平台开关。
	for _, stmt := range []string{`RESET app.current_tenant_id`, `RESET app.rls_platform`} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	tables := []string{
		"model_quality_profiles", // 0022
		"sandbox_jobs",           // 0023
		"routing_privacy_settings", // 0024
		"provider_credentials",   // 0031（父表 EXISTS）
		"call_records",           // 0031
		"budget_reservations",    // 0031
	}
	for _, table := range tables {
		var denied int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&denied); err != nil {
			t.Errorf("%s 默认拒绝查询失败: %v", table, err)
			continue
		}
		if denied != 0 {
			t.Errorf("%s 无租户上下文应返回 0 行，实际 %d", table, denied)
		}
	}

	// 平台作用域：至少能读（行数可能非空，只断言查询不报错）。
	if _, err := conn.ExecContext(ctx, `SET app.rls_platform = on`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `RESET app.rls_platform`) }()
	for _, table := range tables {
		var n int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
			t.Errorf("%s 平台作用域查询失败: %v", table, err)
		}
	}
}
