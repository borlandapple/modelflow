-- 修正开发 API Key 的 key_hash（早期 seed_admin.sql 写的是占位符 'REPLACE_WITH_REAL_KEY_HASH'）。
-- 明文（仅开发用途，已文档披露）：mf_dev_key_2f9c8a7e1b4d6a0c3e5f7a9b1c3d5e7f
-- key_hash = sha256hex(明文)。fresh install 由更新后的 seed_admin.sql 直接写入真值，此处兜底既有库。
UPDATE iam_api_keys
SET key_hash   = '9b94e294711598595a1da1705041422c5a80addd1ef5812d8af1bfa197af0776',
    key_prefix = 'mf_dev_key',
    status     = 'active',
    updated_at = NOW()
WHERE id = '00000000-0000-0000-0000-000000000003'
  AND key_hash = 'REPLACE_WITH_REAL_KEY_HASH';
