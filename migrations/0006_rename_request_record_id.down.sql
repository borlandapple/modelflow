-- 回滚 0006：恢复历史表的 request_id 列名与索引名。
-- 注意：该命名正是本次修复的隐患来源，仅用于迁移回滚。

ALTER INDEX IF EXISTS idx_quality_results_request_record_id
    RENAME TO idx_quality_results_request_id;
ALTER INDEX IF EXISTS idx_call_records_request_record_id
    RENAME TO idx_call_records_request_id;
ALTER INDEX IF EXISTS idx_router_decisions_request_record_id
    RENAME TO idx_router_decisions_request_id;
ALTER INDEX IF EXISTS idx_prompt_optimization_runs_request_record_id
    RENAME TO idx_prompt_optimization_runs_request_id;

ALTER TABLE budget_reservations RENAME COLUMN request_record_id TO request_id;
ALTER TABLE usage_ledger RENAME COLUMN request_record_id TO request_id;
ALTER TABLE quality_results RENAME COLUMN request_record_id TO request_id;
ALTER TABLE call_records RENAME COLUMN request_record_id TO request_id;
ALTER TABLE router_decisions RENAME COLUMN request_record_id TO request_id;
ALTER TABLE prompt_optimization_runs RENAME COLUMN request_record_id TO request_id;
