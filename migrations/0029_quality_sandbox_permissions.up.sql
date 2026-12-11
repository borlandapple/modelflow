-- F0-1: 补齐质量画像写操作与沙箱作业读操作的权限码。
-- 此前 authzTable 只登记 GET /api/v1/quality，画像权重更新与沙箱作业查询
-- 落到「仅要求已认证」分支，任何低权主体（含 chat:execute 的 API Key）均可调用。
-- operator 为运维读写角色，授予两个新权限；viewer 保持只读；admin 持有 "*" 无需单列。

INSERT INTO iam_role_permissions (role_id, permission) VALUES
    ('00000000-0000-0000-0000-0000000000a2', 'quality:write'),
    ('00000000-0000-0000-0000-0000000000a2', 'sandbox:read')
ON CONFLICT DO NOTHING;
