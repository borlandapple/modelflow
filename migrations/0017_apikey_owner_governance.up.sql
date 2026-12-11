-- API Key 治理：key 归属用户（owner 必填）、权限随 owner 实时继承、
-- 生命周期随用户、状态可独立启用/禁用（新增 disabled）。
-- permissions 列自此不再作为授权依据（仅历史展示），授权改为解析 owner 角色。

-- 1) 无主 key 回填给种子 admin，然后 user_id 必填
UPDATE iam_api_keys
SET user_id = '00000000-0000-0000-0000-000000000002'
WHERE user_id IS NULL;

ALTER TABLE iam_api_keys ALTER COLUMN user_id SET NOT NULL;

-- 2) 状态扩展：允许独立启用/禁用
ALTER TABLE iam_api_keys DROP CONSTRAINT iam_api_keys_status_check;
ALTER TABLE iam_api_keys ADD CONSTRAINT iam_api_keys_status_check
    CHECK (status IN ('active', 'disabled', 'revoked', 'expired'));

-- 3) 数据面执行权限进目录：operator 授予 chat:execute（admin 经通配 * 天然拥有）
INSERT INTO iam_role_permissions (role_id, permission)
VALUES ('00000000-0000-0000-0000-0000000000a2', 'chat:execute')
ON CONFLICT DO NOTHING;

CREATE INDEX IF NOT EXISTS idx_iam_api_keys_user ON iam_api_keys(user_id) WHERE status IN ('active','disabled');
