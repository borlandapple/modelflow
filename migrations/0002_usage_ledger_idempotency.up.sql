-- ============================================================
-- Migration 0002: Usage Ledger 幂等与查询索引
-- 同一 Provider 调用（call_record_id）只允许一条账本记录
-- ============================================================

CREATE UNIQUE INDEX IF NOT EXISTS uq_usage_ledger_call_record
ON usage_ledger (call_record_id);

CREATE INDEX IF NOT EXISTS idx_usage_ledger_tenant_time
ON usage_ledger (tenant_id, recorded_at DESC);

CREATE INDEX IF NOT EXISTS idx_model_price_versions_effective
ON model_price_versions (model_id, effective_from DESC);
