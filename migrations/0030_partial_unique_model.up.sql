-- F2-6：软删除与唯一键冲突修复。
--
-- 0001_init 的 UNIQUE(provider_id, external_model_id) 在 0028 引入软删除后产生冲突：
-- 归档行仍占唯一键，同一外部模型 ID 无法重新创建（Create/ExistsForProvider 不排除 deleted_at）。
-- 改为部分唯一索引：只允许未归档行之间唯一，归档行可重复存在（历史追溯用）。

-- PostgreSQL 的 UNIQUE 约束由同名索引支撑，DROP CONSTRAINT 会连带删除索引。
ALTER TABLE model_registry DROP CONSTRAINT IF EXISTS model_registry_provider_id_external_model_id_key;

-- 兜底：若约束名因环境差异不存在但索引还在，按列签名删除。
DROP INDEX IF EXISTS model_registry_provider_id_external_model_id_key;

CREATE UNIQUE INDEX IF NOT EXISTS uq_model_registry_provider_external_active
    ON model_registry (provider_id, external_model_id)
    WHERE deleted_at IS NULL;

COMMENT ON INDEX uq_model_registry_provider_external_active IS
    '未归档模型按 (provider_id, external_model_id) 唯一；归档行不参与唯一性，允许同 ID 重建。';
