-- 修复：provider_repo.SetEncryptedSecret 依赖 ON CONFLICT (provider_id, credential_type)，
-- 但 0001 建表时未创建对应唯一约束。先去重（保留每个类型最新一条），再补唯一索引。

DELETE FROM provider_credentials a
USING provider_credentials b
WHERE a.provider_id = b.provider_id
  AND a.credential_type = b.credential_type
  AND (a.created_at < b.created_at OR (a.created_at = b.created_at AND a.id < b.id));

CREATE UNIQUE INDEX IF NOT EXISTS uq_provider_credentials_provider_type
    ON provider_credentials (provider_id, credential_type);
