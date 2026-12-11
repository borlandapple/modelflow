-- ============================================================================
-- 回滚 0021 RLS 租户隔离
-- ============================================================================

DO $$
DECLARE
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
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON %I', t);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t);
    END LOOP;

    FOREACH t IN ARRAY loose_tables LOOP
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation_with_system ON %I', t);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t);
    END LOOP;
END $$;

ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM mf_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE USAGE, SELECT ON SEQUENCES FROM mf_app;
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM mf_app;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM mf_app;
REVOKE USAGE ON SCHEMA public FROM mf_app;
-- 角色是 cluster 级对象：多数据库共享同一 PostgreSQL 实例时，其他库可能仍持有对 mf_app
-- 的授权，导致 DROP ROLE 失败。此处 best-effort——角色残留不影响回滚正确性，0021 up
-- 的 CREATE ROLE 有 IF NOT EXISTS 保护，下次迁移可复用（F2-5）。
DO $$
BEGIN
    DROP ROLE IF EXISTS mf_app;
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'mf_app role not dropped (still referenced by other databases): %', SQLERRM;
END $$;

DROP FUNCTION IF EXISTS rls_row_visible(uuid);
DROP FUNCTION IF EXISTS app_platform_scope();
DROP FUNCTION IF EXISTS current_tenant_id();
