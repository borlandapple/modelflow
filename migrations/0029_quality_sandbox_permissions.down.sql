-- 回滚 F0-1 新增的权限映射。
DELETE FROM iam_role_permissions
WHERE role_id = '00000000-0000-0000-0000-0000000000a2'
  AND permission IN ('quality:write', 'sandbox:read');
