-- 修复 seed_admin.sql 中的占位 bcrypt hash（'$2a$10$REPLACE_WITH_REAL_BCRYPT_HASH' 无效，
-- 导致登录永远无法通过 bcrypt 校验）。开发口令：admin123。
-- 生产环境请通过 scripts/gen-bcrypt-hash 生成强口令后替换，并修改默认密码。

UPDATE iam_users
SET password_hash = '$2a$10$3KP7H2AhHYnK6Ni/eiSPWeHTdpjBLq2Rt3Z8u1vrfrj51SwDLHezG',
    updated_at = NOW()
WHERE id = '00000000-0000-0000-0000-000000000002'
  AND password_hash = '$2a$10$REPLACE_WITH_REAL_BCRYPT_HASH';
