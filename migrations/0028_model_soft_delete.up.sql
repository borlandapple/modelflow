-- P2-10：模型归档（软删除）。
-- model_registry 被 router_decisions / call_records / usage_ledger / quality_results
-- 等历史表引用，硬删除会破坏成本与审计链路。删除时若存在引用，改为归档：
-- 置 enabled=false / status='disabled' / deleted_at=NOW()，历史仍可追溯，模型从数据面消失。
ALTER TABLE model_registry
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_model_registry_deleted_at
    ON model_registry (deleted_at) WHERE deleted_at IS NOT NULL;

COMMENT ON COLUMN model_registry.deleted_at IS
    '归档时间：非空表示模型已被“删除”（保留历史引用，数据面不可见），可通过恢复接口清空。';
