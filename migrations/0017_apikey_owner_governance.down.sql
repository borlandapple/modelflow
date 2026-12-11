DROP INDEX IF EXISTS idx_iam_api_keys_user;

DELETE FROM iam_role_permissions
WHERE role_id = '00000000-0000-0000-0000-0000000000a2' AND permission = 'chat:execute';

UPDATE iam_api_keys SET status = 'active' WHERE status = 'disabled';
ALTER TABLE iam_api_keys DROP CONSTRAINT iam_api_keys_status_check;
ALTER TABLE iam_api_keys ADD CONSTRAINT iam_api_keys_status_check
    CHECK (status IN ('active', 'revoked', 'expired'));

ALTER TABLE iam_api_keys ALTER COLUMN user_id DROP NOT NULL;
