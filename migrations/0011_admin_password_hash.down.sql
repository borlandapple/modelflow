UPDATE iam_users
SET password_hash = '$2a$10$REPLACE_WITH_REAL_BCRYPT_HASH',
    updated_at = NOW()
WHERE id = '00000000-0000-0000-0000-000000000002'
  AND password_hash = '$2a$10$3KP7H2AhHYnK6Ni/eiSPWeHTdpjBLq2Rt3Z8u1vrfrj51SwDLHezG';
