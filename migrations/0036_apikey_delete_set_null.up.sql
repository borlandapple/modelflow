-- API Key 永久删除：只允许用户删除 status='revoked' 的 key（服务层强制校验）。
-- request_records.api_key_id 原外键无 ON DELETE 规则，直接删除会触发外键冲突。
-- 改为 ON DELETE SET NULL：请求记录保留用于审计/追溯，仅解除与凭据的关联。

ALTER TABLE request_records DROP CONSTRAINT IF EXISTS request_records_api_key_id_fkey;
ALTER TABLE request_records
    ADD CONSTRAINT request_records_api_key_id_fkey
    FOREIGN KEY (api_key_id) REFERENCES iam_api_keys(id) ON DELETE SET NULL;

COMMENT ON CONSTRAINT request_records_api_key_id_fkey ON request_records IS
    '删除吊销的 API Key 时置空关联，保留历史请求记录。';
