-- ============================================================================
-- 0023 P1-2 代码沙箱作业表
--
-- 模型输出中的代码属于不可信输入：质量评估只写入 queued 作业与 P0-1 Outbox，
-- 由独立 Sandbox Worker 调用 Docker 执行器并回填结果。API 服务不接触 Docker。
-- 与 0021/0022 一致启用租户 RLS。
-- ============================================================================

CREATE TABLE IF NOT EXISTS sandbox_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    request_id TEXT,
    call_record_id UUID,
    model_id UUID,
    language VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued','running','passed','failed','timeout','error','cancelled')),
    -- 记录不可信源码的摘要与大小；源码本体只在 payload 中保存，绝不写日志。
    source_sha256 CHAR(64) NOT NULL,
    source_bytes INTEGER NOT NULL,
    payload JSONB NOT NULL,
    result JSONB,
    error TEXT,
    attempts INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sandbox_jobs_tenant_created
    ON sandbox_jobs (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sandbox_jobs_request
    ON sandbox_jobs (request_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sandbox_jobs_status
    ON sandbox_jobs (status, created_at)
    WHERE status IN ('queued', 'running');

ALTER TABLE sandbox_jobs ENABLE ROW LEVEL SECURITY;
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies
        WHERE schemaname = 'public' AND tablename = 'sandbox_jobs'
          AND policyname = 'tenant_isolation') THEN
        CREATE POLICY tenant_isolation ON sandbox_jobs
            USING (rls_row_visible(tenant_id))
            WITH CHECK (rls_row_visible(tenant_id));
    END IF;
END $$;

COMMENT ON TABLE sandbox_jobs IS
    'P1-2 代码沙箱作业：质量评估入队、Sandbox Worker 使用一次性 Docker 容器执行并回填结果。';
COMMENT ON COLUMN sandbox_jobs.payload IS
    '包含不可信源码与受限执行参数；仅 Worker 读取，禁止进入访问日志与审计快照。';
COMMENT ON COLUMN sandbox_jobs.result IS
    'DockerRunner 的结构化结果（passed/exit_code/timed_out/detail/duration_ms）。';
