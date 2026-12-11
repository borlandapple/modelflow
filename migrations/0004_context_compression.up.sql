-- P06 Commit 阶段：上下文压缩运行记录与原始/压缩/摘要快照。
-- 复用 request_records 作为追溯入口：request_id → compression_id → 快照。

CREATE TABLE IF NOT EXISTS context_compression_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES request_records(id) ON DELETE CASCADE,
    tenant_id UUID,
    model_id TEXT,
    status TEXT NOT NULL CHECK (status IN (
        'skipped', 'succeeded', 'no_benefit', 'failed', 'rejected', 'rolled_back'
    )),
    original_tokens BIGINT NOT NULL DEFAULT 0,
    compressed_tokens BIGINT NOT NULL DEFAULT 0,
    saved_tokens BIGINT NOT NULL DEFAULT 0,
    saving_ratio NUMERIC(10, 6) NOT NULL DEFAULT 0,
    budget JSONB NOT NULL DEFAULT '{}'::jsonb,
    policy JSONB NOT NULL DEFAULT '{}'::jsonb,
    summarized BOOLEAN NOT NULL DEFAULT FALSE,
    summary_tokens BIGINT NOT NULL DEFAULT 0,
    summary_model TEXT,
    summary_input_tokens BIGINT NOT NULL DEFAULT 0,
    summary_output_tokens BIGINT NOT NULL DEFAULT 0,
    summary_cost NUMERIC(20, 8) NOT NULL DEFAULT 0,
    summary_duration_ms BIGINT NOT NULL DEFAULT 0,
    summarized_messages INT NOT NULL DEFAULT 0,
    warnings JSONB NOT NULL DEFAULT '[]'::jsonb,
    rollback_reason TEXT,
    duration_ms BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS context_compression_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    compression_id UUID NOT NULL REFERENCES context_compression_runs(id) ON DELETE CASCADE,
    version_type TEXT NOT NULL CHECK (version_type IN ('original', 'compressed', 'summary')),
    content_hash TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (compression_id, version_type)
);

CREATE INDEX IF NOT EXISTS idx_context_compression_runs_request_id
    ON context_compression_runs(request_id);
CREATE INDEX IF NOT EXISTS idx_context_compression_runs_created_at
    ON context_compression_runs(created_at);
CREATE INDEX IF NOT EXISTS idx_context_compression_snapshots_compression_id
    ON context_compression_snapshots(compression_id);
