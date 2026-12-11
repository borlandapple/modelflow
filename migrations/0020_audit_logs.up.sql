-- P0-2 审计日志表（补齐 0001_init.down.sql:36 中被 DROP 但从未由 up 迁移创建的表）。
--
-- 设计取舍（详见 docs/14-ai-development/06-未实现项与后续实现计划.md）：
-- 1. 表名采用数据库基线的 audit_logs；字段在基线 13 列基础上，吸收安全审计规范
--    (docs/10-security/07) 的 event_code/category/severity/request_id/trace_id/
--    before_data/after_data/metadata/event_hash/previous_hash。
-- 2. request_id / resource_id 用 VARCHAR(128) 而非 UUID：实际请求 ID 由
--    idgen.NewShort() 生成短字符串，模型 ID 也可能是外部模型名（如 qwen3.5:9b）。
-- 3. 故意不建 tenant_id / actor_user_id 外键：审计记录不得因用户或租户被删除而丢失，
--    也不能让用户删除操作被历史审计阻塞（符合安全规范 10.2 说明）。
-- 4. append-only 由数据库触发器强制，普通管理 API 无 UPDATE/DELETE 通道。
-- 5. event_hash / previous_hash 本期写入自校验哈希（单条防篡改），完整哈希链与
--    Merkle 检查点属 P1；字段提前落地以免后续改表。

DROP TABLE IF EXISTS audit_logs;

CREATE TABLE audit_logs (
    id               UUID PRIMARY KEY,
    tenant_id        UUID,
    actor_user_id    UUID,
    actor_api_key_id UUID,
    actor_type       VARCHAR(30)  NOT NULL,
    actor_email      VARCHAR(255),

    event_code  VARCHAR(128) NOT NULL,
    category    VARCHAR(64)  NOT NULL DEFAULT 'GENERAL',
    severity    VARCHAR(16)  NOT NULL DEFAULT 'INFO',
    action      VARCHAR(128) NOT NULL,

    resource_type VARCHAR(80)  NOT NULL DEFAULT 'UNKNOWN',
    resource_id   VARCHAR(128),

    request_id VARCHAR(128),
    trace_id   VARCHAR(128),

    source_ip  INET,
    user_agent VARCHAR(1024),

    result      VARCHAR(20) NOT NULL,
    status_code INTEGER,
    reason_code VARCHAR(128),
    description VARCHAR(1024),

    before_data JSONB,
    after_data  JSONB,
    metadata    JSONB,

    -- 自校验哈希：SHA256(canonical_payload)。P1 将升级为
    -- SHA256(canonical_payload || previous_hash) 的租户级哈希链。
    event_hash    BYTEA,
    previous_hash BYTEA,

    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT ck_audit_logs_actor_type
        CHECK (actor_type IN ('USER', 'API_KEY', 'SYSTEM', 'WORKER')),
    CONSTRAINT ck_audit_logs_result
        CHECK (result IN ('SUCCESS', 'FAILED', 'DENIED'))
);

CREATE INDEX idx_audit_logs_tenant_created
    ON audit_logs (tenant_id, occurred_at DESC);
CREATE INDEX idx_audit_logs_actor
    ON audit_logs (actor_user_id, occurred_at DESC);
CREATE INDEX idx_audit_logs_resource
    ON audit_logs (resource_type, resource_id, occurred_at DESC);
CREATE INDEX idx_audit_logs_event_code
    ON audit_logs (event_code, occurred_at DESC);
CREATE INDEX idx_audit_logs_request
    ON audit_logs (request_id);
CREATE INDEX idx_audit_logs_trace
    ON audit_logs (trace_id);
CREATE INDEX idx_audit_logs_abnormal
    ON audit_logs (occurred_at DESC)
    WHERE result <> 'SUCCESS';
CREATE INDEX idx_audit_logs_severity
    ON audit_logs (occurred_at DESC)
    WHERE severity IN ('HIGH', 'CRITICAL');

-- 只追加：任何 UPDATE / DELETE 直接被数据库拒绝（含管理员）。
CREATE OR REPLACE FUNCTION audit_logs_append_only() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only (attempted %)', TG_OP;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_logs_append_only
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_append_only();

-- 审计读取权限：admin 角色本身持 '*'，此处显式登记使权限目录与前端一致。
INSERT INTO iam_role_permissions (role_id, permission)
SELECT id, 'audit:read'
FROM iam_roles
WHERE name = 'admin' AND tenant_id IS NULL
ON CONFLICT DO NOTHING;
