-- ============================================================
-- Migration 0046: 响应缓存条目（精确 hash 缓存）
-- - 同一租户 + 同一归一化请求 key 唯一；命中不写账本、不扣预算。
-- - payload 保存完整响应 JSON（非流式 ChatResponse 或流式 []ChatChunk）。
-- - expires_at 由服务层 TTL 写入，查询时按 NOW() 过滤。
-- - 应用账号当前 BYPASSRLS，租户隔离必须在 SQL 显式带 tenant_id。
-- ============================================================

CREATE TABLE IF NOT EXISTS response_cache_entries (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    cache_key     TEXT NOT NULL,
    kind          TEXT NOT NULL CHECK (kind IN ('completion', 'stream')),
    payload       JSONB NOT NULL,
    input_tokens  BIGINT NOT NULL DEFAULT 0,
    output_tokens BIGINT NOT NULL DEFAULT 0,
    cached_tokens BIGINT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at    TIMESTAMPTZ NOT NULL,
    CONSTRAINT response_cache_entries_tenant_key UNIQUE (tenant_id, cache_key)
);

CREATE INDEX IF NOT EXISTS idx_response_cache_entries_expiry
    ON response_cache_entries (expires_at);

COMMENT ON TABLE response_cache_entries IS
    '网关精确响应缓存；命中直接回放，不产生 usage_ledger / budget 记录';
