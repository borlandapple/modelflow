-- 修复 request_id 类型隐患：
-- context_compression_runs.request_id 实际存储的是 request_records.id（UUID），
-- 而业务层 request_id 是 TEXT，两者同名但类型不同，容易把文本 request_id 误写入 UUID 列。
-- 重命名为 request_record_id，明确其为 request_records 主键的外键。

ALTER TABLE context_compression_runs
    RENAME COLUMN request_id TO request_record_id;

ALTER INDEX IF EXISTS idx_context_compression_runs_request_id
    RENAME TO idx_context_compression_runs_request_record_id;
