-- P04 Prompt 引擎：规则优化运行记录与原始/优化快照。
-- 原有 prompt_optimization_runs 只记录 Token 变化，这里补齐可追溯所需的元数据与快照表。

ALTER TABLE prompt_optimization_runs
    ADD COLUMN IF NOT EXISTS tenant_id UUID,
    ADD COLUMN IF NOT EXISTS model_id TEXT,
    ADD COLUMN IF NOT EXISTS rule_version TEXT,
    ADD COLUMN IF NOT EXISTS validation_status TEXT,
    ADD COLUMN IF NOT EXISTS rollback_reason TEXT,
    ADD COLUMN IF NOT EXISTS metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS duration_ms INT;

CREATE TABLE IF NOT EXISTS prompt_optimization_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    optimization_id UUID NOT NULL REFERENCES prompt_optimization_runs(id) ON DELETE CASCADE,
    version_type TEXT NOT NULL CHECK (version_type IN ('original', 'optimized')),
    content_hash TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (optimization_id, version_type)
);

CREATE INDEX IF NOT EXISTS idx_prompt_optimization_runs_request_id
    ON prompt_optimization_runs(request_id);
CREATE INDEX IF NOT EXISTS idx_prompt_optimization_runs_created_at
    ON prompt_optimization_runs(created_at);
CREATE INDEX IF NOT EXISTS idx_prompt_optimization_snapshots_optimization_id
    ON prompt_optimization_snapshots(optimization_id);
