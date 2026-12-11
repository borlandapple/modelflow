-- 回滚 F2-6：恢复全量唯一约束（归档行重新占键）。
DROP INDEX IF EXISTS uq_model_registry_provider_external_active;

ALTER TABLE model_registry
    ADD CONSTRAINT model_registry_provider_id_external_model_id_key
    UNIQUE (provider_id, external_model_id);
