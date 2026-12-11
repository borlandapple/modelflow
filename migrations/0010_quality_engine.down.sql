DROP INDEX IF EXISTS idx_quality_results_passed;
DROP INDEX IF EXISTS idx_quality_results_model_evaluated;

ALTER TABLE quality_results
    ALTER COLUMN tenant_id DROP NOT NULL,
    DROP COLUMN IF EXISTS duration_ms,
    DROP COLUMN IF EXISTS details,
    DROP COLUMN IF EXISTS model_id,
    DROP COLUMN IF EXISTS tenant_id;
