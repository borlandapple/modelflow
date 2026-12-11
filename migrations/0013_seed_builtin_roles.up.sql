-- 内置角色（tenant_id NULL，全局共享）+ 权限映射。权限字符串与 internal/auth/types/permissions.go 严格一致。
INSERT INTO iam_roles (id, tenant_id, name, description, is_builtin) VALUES
    ('00000000-0000-0000-0000-0000000000a1', NULL, 'admin',    'Full platform access',   true),
    ('00000000-0000-0000-0000-0000000000a2', NULL, 'operator', 'Operational read/write', true),
    ('00000000-0000-0000-0000-0000000000a3', NULL, 'viewer',   'Read-only dashboard',    true)
ON CONFLICT DO NOTHING;

-- admin：通配
INSERT INTO iam_role_permissions (role_id, permission) VALUES
    ('00000000-0000-0000-0000-0000000000a1', '*')
ON CONFLICT DO NOTHING;

-- operator：全部读 + 非破坏性写 + 数据面 chat
INSERT INTO iam_role_permissions (role_id, permission) VALUES
    ('00000000-0000-0000-0000-0000000000a2', 'dashboard:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'provider:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'provider:write'),
    ('00000000-0000-0000-0000-0000000000a2', 'model:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'model:write'),
    ('00000000-0000-0000-0000-0000000000a2', 'router:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'prompt:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'prompt:write'),
    ('00000000-0000-0000-0000-0000000000a2', 'quality:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'usage:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'cost:read'),
    ('00000000-0000-0000-0000-0000000000a2', 'budget:read')
ON CONFLICT DO NOTHING;

-- viewer：只读 dashboard
INSERT INTO iam_role_permissions (role_id, permission) VALUES
    ('00000000-0000-0000-0000-0000000000a3', 'dashboard:read')
ON CONFLICT DO NOTHING;
