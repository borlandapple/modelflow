-- 回滚 0005：恢复 request_id 列名与索引名。
-- 注意：该命名正是本次修复的隐患来源，仅用于迁移回滚。

ALTER INDEX IF EXISTS idx_context_compression_runs_request_record_id
    RENAME TO idx_context_compression_runs_request_id;

ALTER TABLE context_compression_runs
    RENAME COLUMN request_record_id TO request_id;
