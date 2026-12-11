-- iam_users 接入 RBAC（role_id 外键）+ JWT 吊销时间戳。
-- 顺序：加可空列 → 回填 → 约束 NOT NULL → 去掉旧 role CHECK（role 文本降级为显示标签）。

ALTER TABLE iam_users ADD COLUMN IF NOT EXISTS role_id UUID REFERENCES iam_roles(id);
ALTER TABLE iam_users ADD COLUMN IF NOT EXISTS tokens_valid_after TIMESTAMPTZ NOT NULL DEFAULT NOW();

-- 回填：按既有 role 文本匹配内置角色
UPDATE iam_users u SET role_id = r.id
FROM iam_roles r
WHERE u.role_id IS NULL AND r.tenant_id IS NULL AND r.is_builtin AND r.name = u.role;

-- 兜底：任何未匹配到内置角色的用户归 admin（保证 NOT NULL 可满足）
UPDATE iam_users
SET role_id = (SELECT id FROM iam_roles WHERE tenant_id IS NULL AND name = 'admin' LIMIT 1)
WHERE role_id IS NULL;

ALTER TABLE iam_users ALTER COLUMN role_id SET NOT NULL;

-- role 文本不再受 CHECK 约束（自定义角色名可不在三值内），仅作显示标签，改角色时由服务层同步
ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check;

CREATE INDEX IF NOT EXISTS idx_iam_users_role_id ON iam_users(role_id);
