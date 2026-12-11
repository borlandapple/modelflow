-- 回滚：把 role 文本收敛回内置三值，重建 CHECK，删除新列。
UPDATE iam_users
SET role = CASE WHEN role IN ('admin','operator','viewer') THEN role ELSE 'viewer' END;

ALTER TABLE iam_users ALTER COLUMN role_id DROP NOT NULL;
ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check;
ALTER TABLE iam_users ADD CONSTRAINT iam_users_role_check CHECK (role IN ('admin','operator','viewer'));

DROP INDEX IF EXISTS idx_iam_users_role_id;
ALTER TABLE iam_users DROP COLUMN IF EXISTS tokens_valid_after;
ALTER TABLE iam_users DROP COLUMN IF EXISTS role_id;
