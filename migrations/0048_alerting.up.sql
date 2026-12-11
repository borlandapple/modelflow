-- ============================================================
-- Migration 0048: 成本 / 质量告警规则与事件
-- 用途：规则由运维在管理页配置（tenant_id NULL = 全租户系统级规则），
--       评估器在 API 进程周期执行；触发事件落 alert_events 并按租户隔离。
--       通知投递走 Outbox + Worker（TaskNotifyWebhook），复用退避与死信。
-- 设计依据：docs/13-operations/08-系统调优清单.md #7
-- ============================================================

CREATE TABLE IF NOT EXISTS alert_rules (
    id UUID PRIMARY KEY,
    -- NULL = 系统级规则（对所有租户生效）；非 NULL = 单租户规则。
    tenant_id UUID,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN
        ('budget_threshold', 'cost_spike', 'provider_health',
         'cache_hit_anomaly', 'routing_misjudgement')),
    -- 主阈值：预算比例 / 成本倍数 / 命中率下限 / 误判率上限（依 kind 而定）。
    threshold NUMERIC(20, 8) NOT NULL,
    -- 评估窗口（分钟）；预算阈值类忽略此字段。
    window_minutes INT NOT NULL DEFAULT 60,
    -- 冷却期（分钟）：同一规则在冷却期内只触发一次，防轰炸。
    cooldown_minutes INT NOT NULL DEFAULT 60,
    -- 通知目标（Webhook URL 列表 JSON 数组）；为空表示只记录不通知。
    webhooks JSONB NOT NULL DEFAULT '[]'::jsonb,
    enabled BOOLEAN NOT NULL DEFAULT true,
    -- 维度过滤（可选）：限定到某 Provider / 模型；空表示全部。
    provider_id UUID,
    model_id UUID,
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE alert_rules IS '成本/质量告警规则；tenant_id NULL 表示系统级';
COMMENT ON COLUMN alert_rules.kind IS 'budget_threshold/cost_spike/provider_health/cache_hit_anomaly/routing_misjudgement';
COMMENT ON COLUMN alert_rules.threshold IS '主阈值；预算=使用率(0-1)、成本=倍数、命中率=下限(0-1)、误判率=上限(0-1)';

CREATE INDEX IF NOT EXISTS idx_alert_rules_enabled ON alert_rules (enabled, kind);
CREATE INDEX IF NOT EXISTS idx_alert_rules_tenant ON alert_rules (tenant_id);

CREATE TABLE IF NOT EXISTS alert_events (
    id UUID PRIMARY KEY,
    rule_id UUID NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
    -- 触发时归属的租户（系统级规则可能对应多个租户，逐租户落事件）。
    tenant_id UUID,
    kind TEXT NOT NULL,
    severity TEXT NOT NULL CHECK (severity IN ('warning', 'critical')),
    -- 触发时的实际观测值（与 rule.threshold 同口径）。
    observed NUMERIC(20, 8) NOT NULL,
    threshold NUMERIC(20, 8) NOT NULL,
    -- 维度（provider_id / model_id / complexity 等）与补充说明。
    dimensions JSONB NOT NULL DEFAULT '{}'::jsonb,
    message TEXT NOT NULL,
    fired_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE alert_events IS '告警触发事件（只增不改），带租户/Provider/模型维度';

CREATE INDEX IF NOT EXISTS idx_alert_events_tenant_fired
    ON alert_events (tenant_id, fired_at DESC);
CREATE INDEX IF NOT EXISTS idx_alert_events_rule_fired
    ON alert_events (rule_id, fired_at DESC);

-- RLS 纵深防御：系统级行（tenant_id NULL）与平台作用域可见，租户只能看自己的事件。
ALTER TABLE alert_rules ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON alert_rules;
CREATE POLICY tenant_isolation ON alert_rules
    USING (rls_row_visible(tenant_id))
    WITH CHECK (rls_row_visible(tenant_id));

ALTER TABLE alert_events ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON alert_events;
CREATE POLICY tenant_isolation ON alert_events
    USING (rls_row_visible(tenant_id))
    WITH CHECK (rls_row_visible(tenant_id));

-- 告警管理权限：operator 读写、viewer 只读；admin 持有 "*" 无需单列。
INSERT INTO iam_role_permissions (role_id, permission) VALUES
    ('00000000-0000-0000-0000-0000000000a2', 'alert:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'alert:write'),
    ('00000000-0000-0000-0000-0000000000a3', 'alert:read')
ON CONFLICT DO NOTHING;
