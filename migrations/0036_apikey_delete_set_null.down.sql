-- 回滚 0036：恢复为无级联规则的原始外键。
-- 注意：迁移生效期间若已删除过 API Key，对应 request_records.api_key_id 已被置空，回滚不会恢复关联。
ALTER TABLE request_records DROP CONSTRAINT IF EXISTS request_records_api_key_id_fkey;
ALTER TABLE request_records
    ADD CONSTRAINT request_records_api_key_id_fkey
    FOREIGN KEY (api_key_id) REFERENCES iam_api_keys(id);
