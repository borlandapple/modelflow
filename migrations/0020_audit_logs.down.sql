DROP TRIGGER IF EXISTS trg_audit_logs_append_only ON audit_logs;
DROP FUNCTION IF EXISTS audit_logs_append_only();

DELETE FROM iam_role_permissions WHERE permission = 'audit:read';

DROP TABLE IF EXISTS audit_logs;
