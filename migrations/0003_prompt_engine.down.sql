DROP TABLE IF EXISTS prompt_optimization_snapshots CASCADE;

ALTER TABLE prompt_optimization_runs
    DROP COLUMN IF EXISTS duration_ms,
    DROP COLUMN IF EXISTS metadata,
    DROP COLUMN IF EXISTS rollback_reason,
    DROP COLUMN IF EXISTS validation_status,
    DROP COLUMN IF EXISTS rule_version,
    DROP COLUMN IF EXISTS model_id,
    DROP COLUMN IF EXISTS tenant_id;
