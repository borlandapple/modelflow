-- ============================================================
-- Migration 0019: Async Worker Queue + Transactional Outbox
-- 用途：账本/预算结算失败时落 Outbox 事实，并生成可重试任务；
--       Worker 通过 PostgreSQL SKIP LOCKED 认领任务，实现 Saga 补偿。
-- 设计依据：docs/08-accounting/04-Usage Ledger账本设计.md（Outbox + Saga）
-- ============================================================

-- 兼容处理：早期手动实验遗留的 worker_tasks 占位表（字段为 retry_count/next_run_at，
-- 不在 migrations 追踪内）。若检测到该旧结构则清理，交由本迁移重建为标准结构。
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_schema = 'public' AND table_name = 'worker_tasks'
    ) AND NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'worker_tasks'
          AND column_name = 'idempotency_key'
    ) THEN
        DROP TABLE IF EXISTS worker_tasks CASCADE;
        DROP INDEX IF EXISTS idx_worker_tasks_status_priority;
    END IF;
END $$;

-- Outbox：不可变事实表，记录需要补偿的业务事件。
-- 与业务写入同事务提交（当业务写在同一 DB 时）；Worker 只读取，不修改事件本身。
CREATE TABLE IF NOT EXISTS outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID,
    event_type TEXT NOT NULL,
    aggregate_type TEXT NOT NULL DEFAULT '',
    aggregate_id TEXT NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'processed', 'failed', 'dead')),
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ,
    CONSTRAINT uq_outbox_idempotency UNIQUE (idempotency_key)
);

COMMENT ON TABLE outbox_events IS 'Transactional outbox: immutable business events requiring compensation';
COMMENT ON COLUMN outbox_events.idempotency_key IS 'Stable key from business operation; duplicate emissions are no-ops';

CREATE INDEX IF NOT EXISTS idx_outbox_pending
    ON outbox_events (status, created_at)
    WHERE status IN ('pending', 'failed');

-- Worker 任务队列：可重试、可认领、可死信。
-- run_at 实现指数退避；locked_at/locked_by 实现多实例竞争下的独占认领。
CREATE TABLE IF NOT EXISTS worker_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    outbox_event_id UUID REFERENCES outbox_events(id) ON DELETE SET NULL,
    tenant_id UUID,
    task_type TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    idempotency_key TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'dead')),
    attempts INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL DEFAULT 5,
    priority INT NOT NULL DEFAULT 0,
    run_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    locked_at TIMESTAMPTZ,
    locked_by TEXT,
    last_error TEXT,
    result JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    CONSTRAINT uq_worker_task_idempotency UNIQUE (idempotency_key)
);

COMMENT ON TABLE worker_tasks IS 'Durable task queue claimed via SELECT ... FOR UPDATE SKIP LOCKED';
COMMENT ON COLUMN worker_tasks.idempotency_key IS 'Derived from outbox idempotency key + task type; guarantees at-most-once execution';

CREATE INDEX IF NOT EXISTS idx_worker_tasks_claim
    ON worker_tasks (status, run_at, priority DESC, created_at)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_worker_tasks_stale_lock
    ON worker_tasks (locked_at)
    WHERE status = 'running';

CREATE INDEX IF NOT EXISTS idx_worker_tasks_outbox
    ON worker_tasks (outbox_event_id)
    WHERE outbox_event_id IS NOT NULL;
