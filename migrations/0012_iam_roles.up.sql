-- RBAC：角色与角色-权限映射。
-- 内置角色 tenant_id IS NULL（跨租户共享）；自定义角色归属具体租户。
CREATE TABLE IF NOT EXISTS iam_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES iam_tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT,
    is_builtin BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

-- NULL tenant 的唯一性 Postgres 默认不约束，用部分唯一索引补上（内置角色名全局唯一）
CREATE UNIQUE INDEX IF NOT EXISTS uq_iam_roles_builtin_name
    ON iam_roles (name) WHERE tenant_id IS NULL;

CREATE TABLE IF NOT EXISTS iam_role_permissions (
    role_id UUID NOT NULL REFERENCES iam_roles(id) ON DELETE CASCADE,
    permission TEXT NOT NULL,
    PRIMARY KEY (role_id, permission)
);
