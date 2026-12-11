-- Rollback Migration 0019: Worker Queue + Outbox
DROP INDEX IF EXISTS idx_worker_tasks_outbox;
DROP INDEX IF EXISTS idx_worker_tasks_stale_lock;
DROP INDEX IF EXISTS idx_worker_tasks_claim;
DROP INDEX IF EXISTS idx_outbox_pending;
DROP TABLE IF EXISTS worker_tasks;
DROP TABLE IF EXISTS outbox_events;
