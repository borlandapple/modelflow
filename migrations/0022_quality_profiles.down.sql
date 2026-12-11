-- 回滚 0022 P1-3 质量画像与 7 态建议动作。

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_policies
        WHERE schemaname = 'public' AND tablename = 'model_quality_profiles'
          AND policyname = 'tenant_isolation') THEN
        DROP POLICY tenant_isolation ON model_quality_profiles;
    END IF;
END $$;

ALTER TABLE model_quality_profiles DISABLE ROW LEVEL SECURITY;
DROP TABLE IF EXISTS model_quality_profiles;

DROP INDEX IF EXISTS idx_quality_results_model_task;
ALTER TABLE quality_results DROP CONSTRAINT IF EXISTS quality_results_suggested_action_check;
ALTER TABLE quality_results DROP COLUMN IF EXISTS suggested_action;
ALTER TABLE quality_results DROP COLUMN IF EXISTS complexity;
ALTER TABLE quality_results DROP COLUMN IF EXISTS task_type;
