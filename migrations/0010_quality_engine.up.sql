-- Phase 08: 质量引擎
-- quality_results 扩展：租户/模型维度 + 检查明细 + 评估耗时（TASK-P08-007/009）
-- failure_category 保持自由文本，取值来自 Go 枚举：
--   STRUCTURE_ERROR / RULE_VIOLATION / CODE_TEST_FAILED / SEMANTIC_POOR / PARTIAL_OK / UNKNOWN

ALTER TABLE quality_results
    ADD COLUMN IF NOT EXISTS tenant_id UUID REFERENCES iam_tenants(id),
    ADD COLUMN IF NOT EXISTS model_id UUID REFERENCES model_registry(id),
    ADD COLUMN IF NOT EXISTS details JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN IF NOT EXISTS duration_ms BIGINT NOT NULL DEFAULT 0;

UPDATE quality_results q SET tenant_id = rr.tenant_id
    FROM request_records rr WHERE rr.id = q.request_record_id AND q.tenant_id IS NULL;

ALTER TABLE quality_results ALTER COLUMN tenant_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_quality_results_model_evaluated
    ON quality_results (model_id, evaluated_at DESC);
CREATE INDEX IF NOT EXISTS idx_quality_results_passed
    ON quality_results (passed);
