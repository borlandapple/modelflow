-- Migration 0048 rollback: 成本 / 质量告警
DROP POLICY IF EXISTS tenant_isolation ON alert_events;
DROP POLICY IF EXISTS tenant_isolation ON alert_rules;
DROP TABLE IF EXISTS alert_events;
DROP TABLE IF EXISTS alert_rules;
DELETE FROM iam_role_permissions WHERE permission IN ('alert:read', 'alert:write');
