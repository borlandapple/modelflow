-- ============================================================================
-- 0022 P1-3 质量多维评分 / 模型质量画像 / 7 态建议动作
--
-- 1) quality_results 增加任务维度与 suggested_action（7 态，CHECK 约束）；
--    既有 upgrade_decision 三态 CHECK 保持不变，两者语义不同：
--      upgrade_decision  内部兼容字段（none / triggered / accepted_with_warning）
--      suggested_action  对外建议（accept / retry_same_model / ... / stop），仅建议不执行
-- 2) model_quality_profiles 按租户 + 模型 + 任务类型 + 复杂度保存画像统计与维度权重；
--    样本量 >= 5 时画像参与质量分覆盖与路由质量信号（types.MinSamplesForRouting）。
-- 3) 画像表与 0021 一致启用 RLS（tenant_id NOT NULL，默认拒绝跨租户）。
-- ============================================================================

ALTER TABLE quality_results
    ADD COLUMN IF NOT EXISTS task_type TEXT NOT NULL DEFAULT 'general',
    ADD COLUMN IF NOT EXISTS complexity TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS suggested_action TEXT;

UPDATE quality_results SET suggested_action = 'accept' WHERE suggested_action IS NULL;
ALTER TABLE quality_results ALTER COLUMN suggested_action SET DEFAULT 'accept';
ALTER TABLE quality_results ALTER COLUMN suggested_action SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'quality_results_suggested_action_check') THEN
        ALTER TABLE quality_results ADD CONSTRAINT quality_results_suggested_action_check
            CHECK (suggested_action IN (
                'accept', 'retry_same_model', 'upgrade_model',
                'change_prompt_strategy', 'human_review', 'reject', 'stop'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_quality_results_model_task
    ON quality_results (model_id, task_type, evaluated_at DESC);

-- ---------- 画像表 ----------

CREATE TABLE IF NOT EXISTS model_quality_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    model_id UUID NOT NULL REFERENCES model_registry(id) ON DELETE CASCADE,
    task_type VARCHAR(64) NOT NULL DEFAULT 'general',
    complexity VARCHAR(32) NOT NULL DEFAULT '',
    sample_count BIGINT NOT NULL DEFAULT 0,
    pass_count BIGINT NOT NULL DEFAULT 0,
    warning_count BIGINT NOT NULL DEFAULT 0,
    failure_count BIGINT NOT NULL DEFAULT 0,
    inconclusive_count BIGINT NOT NULL DEFAULT 0,
    average_score NUMERIC(7, 3) NOT NULL DEFAULT 0,
    pass_rate NUMERIC(8, 6) NOT NULL DEFAULT 0,
    failure_rate NUMERIC(8, 6) NOT NULL DEFAULT 0,
    confidence NUMERIC(8, 6) NOT NULL DEFAULT 0,
    -- {"structure_correctness":0.15, ...}，权重和为 1；按任务类型初始化，可由管理员覆盖。
    dimension_weights JSONB NOT NULL DEFAULT '{}'::jsonb,
    profile_version VARCHAR(50) NOT NULL DEFAULT 'v1',
    window_start TIMESTAMPTZ,
    window_end TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, model_id, task_type, complexity, profile_version)
);

CREATE INDEX IF NOT EXISTS idx_quality_profiles_lookup
    ON model_quality_profiles (tenant_id, model_id, task_type, complexity, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_quality_profiles_model
    ON model_quality_profiles (model_id, sample_count DESC);

ALTER TABLE model_quality_profiles ENABLE ROW LEVEL SECURITY;
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies
        WHERE schemaname = 'public' AND tablename = 'model_quality_profiles'
          AND policyname = 'tenant_isolation') THEN
        CREATE POLICY tenant_isolation ON model_quality_profiles
            USING (rls_row_visible(tenant_id))
            WITH CHECK (rls_row_visible(tenant_id));
    END IF;
END $$;

COMMENT ON TABLE model_quality_profiles IS
    'P1-3 模型质量画像：按租户/模型/任务类型/复杂度隔离统计；采样窗口内样本数>=5 时覆盖静态质量分。';
COMMENT ON COLUMN model_quality_profiles.dimension_weights IS
    '六维评分权重 map[dimension]float64，和为 1；任务类型默认权重见 internal/quality/types。';
