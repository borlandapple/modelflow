-- P1-4：AUTO 路由隐私硬约束（租户级云端模型开关）
--
-- allow_cloud 默认 true 保持既有路由行为；置 false 后：
--   1) 带敏感度标记的敏感请求不会选中云端 Provider 模型；
--   2) 若因此无可用候选，路由直接拒绝（不降级到云端）。
-- 每次决策在被排除候选的 excluded_reason 写入 filtered_by=privacy，便于审计。

CREATE TABLE IF NOT EXISTS routing_privacy_settings (
    tenant_id UUID PRIMARY KEY REFERENCES iam_tenants(id) ON DELETE CASCADE,
    allow_cloud BOOLEAN NOT NULL DEFAULT true,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 与 0021 RLS 策略保持一致：租户只能看/写本租户配置。
ALTER TABLE routing_privacy_settings ENABLE ROW LEVEL SECURITY;
-- 幂等（F2-5）：回滚后重放时策略可能已存在，先 DROP 再 CREATE。
DROP POLICY IF EXISTS tenant_isolation ON routing_privacy_settings;
CREATE POLICY tenant_isolation ON routing_privacy_settings
    USING (rls_row_visible(tenant_id))
    WITH CHECK (rls_row_visible(tenant_id));

COMMENT ON TABLE routing_privacy_settings IS
    'P1-4: 租户级 AUTO 路由隐私策略；allow_cloud=false 时敏感请求硬过滤云端 Provider。';
