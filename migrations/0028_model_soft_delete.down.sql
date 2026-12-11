DROP INDEX IF EXISTS idx_model_registry_deleted_at;
ALTER TABLE model_registry DROP COLUMN IF EXISTS deleted_at;
