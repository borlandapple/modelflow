-- ============================================================================
-- 0021 RLS 租户隔离（P0-3）
--
-- 设计基线：应用层 Tenant Filter + PostgreSQL RLS 双重隔离（docs/10-security/06 第9章）。
-- 本迁移为所有含 tenant_id 的业务表启用行级安全，策略为「默认拒绝」。
--
-- 关键约束：
--   1. 当前应用/迁移使用的 modelflow 账号是 SUPERUSER + BYPASSRLS + 表 owner，
--      PostgreSQL 对这类账号天然不应用 RLS —— 因此本次启用不会破坏现有应用与集成测试。
--      真正受 RLS 约束的是非特权账号（见本迁移创建的 mf_app 角色）。
--   2. 上下文通过事务级 GUC 传递：app.current_tenant_id（uuid 文本）。
--      禁止用跨事务持久的 session 变量，避免连接池复用导致租户上下文泄漏。
--   3. 平台管理员跨租户查询使用显式开关 app.rls_platform=on，
--      该开关必须由应用层在 RBAC 校验通过后设置（禁止使用 BYPASSRLS 账号）。
-- ============================================================================

-- ---------- 1. 上下文函数 ----------

-- 当前租户 ID：GUC 缺失或空串时返回 NULL，策略表达式求值为 NULL → 拒绝访问。
CREATE OR REPLACE FUNCTION current_tenant_id() RETURNS uuid
LANGUAGE sql STABLE AS $$
    SELECT NULLIF(current_setting('app.current_tenant_id', true), '')::uuid
$$;
COMMENT ON FUNCTION current_tenant_id() IS
    'RLS 租户上下文，读取事务级 GUC app.current_tenant_id；缺失返回 NULL（默认拒绝）。';

-- 平台作用域开关：仅在应用层显式授权后置 on，用于合法跨租户操作。
CREATE OR REPLACE FUNCTION app_platform_scope() RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT COALESCE(NULLIF(current_setting('app.rls_platform', true), ''), 'off') = 'on'
$$;
COMMENT ON FUNCTION app_platform_scope() IS
    'RLS 平台管理员跨租户开关，读取事务级 GUC app.rls_platform；默认 off。';

-- 判断某行是否对当前上下文可见（供策略与手工核查复用）。
CREATE OR REPLACE FUNCTION rls_row_visible(p_tenant_id uuid) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT app_platform_scope()
        OR p_tenant_id IS NULL
        OR p_tenant_id = current_tenant_id()
$$;
COMMENT ON FUNCTION rls_row_visible(uuid) IS
    'RLS 可见性判定：平台作用域、系统级 NULL 租户行、或本租户行可见。';

-- ---------- 2. 表策略 ----------

DO $$
DECLARE
    -- tenant_id NOT NULL：只允许本租户行；无上下文默认拒绝。
    strict_tables text[] := ARRAY[
        'budget_accounts',
        'iam_api_keys',
        'iam_users',
        'model_registry',
        'prompt_templates',
        'provider_configs',
        'quality_results',
        'request_records',
        'usage_ledger'
    ];
    -- tenant_id 可空：NULL 为系统级行（内置角色、审计、Outbox/Worker、无租户Run），
    -- 按设计文档要求对租户管理员可见；非 NULL 行仍严格隔离。
    loose_tables text[] := ARRAY[
        'audit_logs',
        'context_compression_runs',
        'iam_roles',
        'outbox_events',
        'prompt_optimization_runs',
        'router_decisions',
        'worker_tasks'
    ];
    t text;
BEGIN
    FOREACH t IN ARRAY strict_tables LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        -- 幂等（F2-5）：回滚后重放 0021 时策略可能仍在（若 down 未删净），先 DROP 再 CREATE。
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON %I', t);
        EXECUTE format($p$
            CREATE POLICY tenant_isolation ON %I
                USING (rls_row_visible(tenant_id))
                WITH CHECK (rls_row_visible(tenant_id))
        $p$, t);
    END LOOP;

    FOREACH t IN ARRAY loose_tables LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation_with_system ON %I', t);
        EXECUTE format($p$
            CREATE POLICY tenant_isolation_with_system ON %I
                USING (rls_row_visible(tenant_id))
                WITH CHECK (rls_row_visible(tenant_id))
        $p$, t);
    END LOOP;
END $$;

COMMENT ON TABLE audit_logs IS
    '审计日志 append-only；RLS 下 tenant_id IS NULL 的系统级事件对租户管理员可见。';

-- ---------- 3. 非特权应用角色 ----------
--
-- 用途：
--   a) 验证：DBA 可 SET ROLE mf_app 模拟应用账号，确认 RLS 真正生效；
--   b) 演进：将来应用切换到非特权账号时，把这个角色改为 LOGIN 并授予对应凭据即可，
--      无需再改 RLS 策略。
-- NOLOGIN + 无 BYPASSRLS + 非 owner，因此严格受 RLS 约束。
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mf_app') THEN
        CREATE ROLE mf_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
END $$;

GRANT USAGE ON SCHEMA public TO mf_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO mf_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO mf_app;

-- 让未来创建的表也自动授权（迁移后续版本新增表时保持角色可用）。
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO mf_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO mf_app;
