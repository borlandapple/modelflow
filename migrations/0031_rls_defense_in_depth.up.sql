-- F2-7 / F2-8：纵深防御与索引补齐。
--
-- F2-7：7 张存敏感/租户派生数据的表无 tenant_id，也未启用 RLS。这些表通过父表外键
--   归属租户，本迁移为每张表加基于父表 tenant_id 的 EXISTS 策略（默认拒绝、平台作用域放行）。
--   同时收紧 router_decisions：tenant_id 为空的行会得到 rls_row_visible(NULL)=true 的全局可见，
--   现加 CHECK 约束禁止空租户落库（历史空行由下面的 UPDATE 回填）。
-- F2-8：高频 tenant_id 过滤字段补前导复合索引；external_model_id 单列查询补索引。
--
-- 注意：当前应用账号 modelflow 为 SUPERUSER + BYPASSRLS，RLS 仅对非特权账号（mf_app）生效；
--   本迁移属纵深防御，不改变应用行为。

-- ---------- 1. 回填 router_decisions 的空 tenant_id（从父表 request_records 取） ----------
UPDATE router_decisions d
SET tenant_id = r.tenant_id
FROM request_records r
WHERE d.request_record_id = r.id
  AND d.tenant_id IS NULL;

-- 空租户决策禁止落库：CHECK 约束（已有空行若无法回填会报错，需人工处理）。
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'router_decisions_tenant_id_not_null'
    ) THEN
        ALTER TABLE router_decisions
            ADD CONSTRAINT router_decisions_tenant_id_not_null
            CHECK (tenant_id IS NOT NULL) NOT VALID;
    END IF;
END $$;

-- ---------- 2. 通用策略 helper：父表租户可见 ----------
-- 复用 rls_row_visible：平台作用域放行，否则要求父租户 == 当前租户。
-- 各表用 EXISTS 子查询把父表 tenant_id 喂进来；子查询为空（孤儿行）时默认拒绝。
CREATE OR REPLACE FUNCTION rls_parent_visible(p_exists boolean, p_tenant_id uuid) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT app_platform_scope() OR (p_exists AND rls_row_visible(p_tenant_id))
$$;
COMMENT ON FUNCTION rls_parent_visible(boolean, uuid) IS
    'RLS 纵深：无 tenant_id 的子表经父表归属判定；p_exists=false（孤儿行）默认拒绝。';

-- ---------- 3. 7 张表启用 RLS + 父表 EXISTS 策略 ----------
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'provider_credentials', 'iam_refresh_tokens', 'call_records',
        'budget_reservations', 'prompt_optimization_snapshots',
        'prompt_template_versions', 'routing_strategy_versions'
    ] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    END LOOP;
END $$;

-- 父表归属链不同（部分父表自身无 tenant_id），逐表写精确策略。
-- 3.1 provider_credentials → provider_configs.tenant_id
DROP POLICY IF EXISTS tenant_isolation ON provider_credentials;
CREATE POLICY tenant_isolation ON provider_credentials
    USING (rls_parent_visible(
        EXISTS (SELECT 1 FROM provider_configs p WHERE p.id = provider_id),
        (SELECT p.tenant_id FROM provider_configs p WHERE p.id = provider_id)))
    WITH CHECK (rls_parent_visible(
        EXISTS (SELECT 1 FROM provider_configs p WHERE p.id = provider_id),
        (SELECT p.tenant_id FROM provider_configs p WHERE p.id = provider_id)));

-- 3.2 iam_refresh_tokens → iam_users.tenant_id
DROP POLICY IF EXISTS tenant_isolation ON iam_refresh_tokens;
CREATE POLICY tenant_isolation ON iam_refresh_tokens
    USING (rls_parent_visible(
        EXISTS (SELECT 1 FROM iam_users u WHERE u.id = user_id),
        (SELECT u.tenant_id FROM iam_users u WHERE u.id = user_id)))
    WITH CHECK (rls_parent_visible(
        EXISTS (SELECT 1 FROM iam_users u WHERE u.id = user_id),
        (SELECT u.tenant_id FROM iam_users u WHERE u.id = user_id)));

-- 3.3 call_records → request_records.tenant_id（子表外键列名是 request_record_id）
DROP POLICY IF EXISTS tenant_isolation ON call_records;
CREATE POLICY tenant_isolation ON call_records
    USING (rls_parent_visible(
        EXISTS (SELECT 1 FROM request_records r WHERE r.id = request_record_id),
        (SELECT r.tenant_id FROM request_records r WHERE r.id = request_record_id)))
    WITH CHECK (rls_parent_visible(
        EXISTS (SELECT 1 FROM request_records r WHERE r.id = request_record_id),
        (SELECT r.tenant_id FROM request_records r WHERE r.id = request_record_id)));

-- 3.4 budget_reservations → budget_accounts.tenant_id
DROP POLICY IF EXISTS tenant_isolation ON budget_reservations;
CREATE POLICY tenant_isolation ON budget_reservations
    USING (rls_parent_visible(
        EXISTS (SELECT 1 FROM budget_accounts b WHERE b.id = budget_account_id),
        (SELECT b.tenant_id FROM budget_accounts b WHERE b.id = budget_account_id)))
    WITH CHECK (rls_parent_visible(
        EXISTS (SELECT 1 FROM budget_accounts b WHERE b.id = budget_account_id),
        (SELECT b.tenant_id FROM budget_accounts b WHERE b.id = budget_account_id)));

-- 3.5 prompt_optimization_snapshots → prompt_optimization_runs.tenant_id（0003 已加该列，外键列名是 optimization_id）
DROP POLICY IF EXISTS tenant_isolation ON prompt_optimization_snapshots;
CREATE POLICY tenant_isolation ON prompt_optimization_snapshots
    USING (rls_parent_visible(
        EXISTS (SELECT 1 FROM prompt_optimization_runs o WHERE o.id = optimization_id),
        (SELECT o.tenant_id FROM prompt_optimization_runs o WHERE o.id = optimization_id)))
    WITH CHECK (rls_parent_visible(
        EXISTS (SELECT 1 FROM prompt_optimization_runs o WHERE o.id = optimization_id),
        (SELECT o.tenant_id FROM prompt_optimization_runs o WHERE o.id = optimization_id)));

-- 3.6 prompt_template_versions → prompt_templates.tenant_id
DROP POLICY IF EXISTS tenant_isolation ON prompt_template_versions;
CREATE POLICY tenant_isolation ON prompt_template_versions
    USING (rls_parent_visible(
        EXISTS (SELECT 1 FROM prompt_templates t WHERE t.id = template_id),
        (SELECT t.tenant_id FROM prompt_templates t WHERE t.id = template_id)))
    WITH CHECK (rls_parent_visible(
        EXISTS (SELECT 1 FROM prompt_templates t WHERE t.id = template_id),
        (SELECT t.tenant_id FROM prompt_templates t WHERE t.id = template_id)));

-- 3.7 routing_strategy_versions → routing_strategies（全局单策略，无 tenant_id）
--    策略表是全局配置，版本快照同属全局：仅平台作用域可见，租户账号不可访问。
DROP POLICY IF EXISTS tenant_isolation ON routing_strategy_versions;
CREATE POLICY tenant_isolation ON routing_strategy_versions
    USING (app_platform_scope())
    WITH CHECK (app_platform_scope());

-- ---------- 4. 索引（F2-8） ----------
-- tenant_id 前导 + 常用时间/状态后缀
CREATE INDEX IF NOT EXISTS idx_audit_logs_tenant_occurred ON audit_logs (tenant_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_model_quality_profiles_tenant_model ON model_quality_profiles (tenant_id, model_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_sandbox_jobs_tenant_created ON sandbox_jobs (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_routing_privacy_tenant ON routing_privacy_settings (tenant_id);
CREATE INDEX IF NOT EXISTS idx_api_keys_tenant_created ON iam_api_keys (tenant_id, created_at DESC);
-- quality_results 无独立时间列，用 id 作稳定后缀即可满足 tenant 前导过滤。
CREATE INDEX IF NOT EXISTS idx_quality_results_tenant ON quality_results (tenant_id);
CREATE INDEX IF NOT EXISTS idx_outbox_events_tenant_created ON outbox_events (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_worker_tasks_tenant_created ON worker_tasks (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_model_registry_external_model ON model_registry (external_model_id);
-- 决策表 tenant_id 过滤（列表/统计按租户）
CREATE INDEX IF NOT EXISTS idx_router_decisions_tenant_decided ON router_decisions (tenant_id, decided_at DESC);
