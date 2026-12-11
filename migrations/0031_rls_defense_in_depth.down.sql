-- 回滚 F2-7 / F2-8

-- 1. 移除决策空租户约束
ALTER TABLE router_decisions DROP CONSTRAINT IF EXISTS router_decisions_tenant_id_not_null;

-- 2. 删除 7 张表策略与 RLS
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'provider_credentials', 'iam_refresh_tokens', 'call_records',
        'budget_reservations', 'prompt_optimization_snapshots',
        'prompt_template_versions', 'routing_strategy_versions'
    ] LOOP
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON %I', t);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t);
    END LOOP;
END $$;

DROP FUNCTION IF EXISTS rls_parent_visible(boolean, uuid);

-- 3. 删除索引
DROP INDEX IF EXISTS idx_audit_logs_tenant_occurred;
DROP INDEX IF EXISTS idx_model_quality_profiles_tenant_model;
DROP INDEX IF EXISTS idx_sandbox_jobs_tenant_created;
DROP INDEX IF EXISTS idx_routing_privacy_tenant;
DROP INDEX IF EXISTS idx_api_keys_tenant_created;
DROP INDEX IF EXISTS idx_quality_results_tenant_created;
DROP INDEX IF EXISTS idx_outbox_events_tenant_created;
DROP INDEX IF EXISTS idx_worker_tasks_tenant_created;
DROP INDEX IF EXISTS idx_model_registry_external_model;
DROP INDEX IF EXISTS idx_router_decisions_tenant_decided;
