-- 统一历史表命名：request_id → request_record_id。
-- 这些列实际存储 request_records.id（UUID），与业务层 request_id（TEXT）同名但类型不同，
-- 统一改名以消除「把文本 request_id 写入 UUID 列」的隐患。
-- context_compression_runs 已在 0005 完成重命名。

ALTER TABLE prompt_optimization_runs RENAME COLUMN request_id TO request_record_id;
ALTER TABLE router_decisions RENAME COLUMN request_id TO request_record_id;
ALTER TABLE call_records RENAME COLUMN request_id TO request_record_id;
ALTER TABLE quality_results RENAME COLUMN request_id TO request_record_id;
ALTER TABLE usage_ledger RENAME COLUMN request_id TO request_record_id;
ALTER TABLE budget_reservations RENAME COLUMN request_id TO request_record_id;

ALTER INDEX IF EXISTS idx_prompt_optimization_runs_request_id
    RENAME TO idx_prompt_optimization_runs_request_record_id;
ALTER INDEX IF EXISTS idx_router_decisions_request_id
    RENAME TO idx_router_decisions_request_record_id;
ALTER INDEX IF EXISTS idx_call_records_request_id
    RENAME TO idx_call_records_request_record_id;
ALTER INDEX IF EXISTS idx_quality_results_request_id
    RENAME TO idx_quality_results_request_record_id;
