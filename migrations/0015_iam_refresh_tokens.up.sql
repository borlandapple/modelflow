-- 刷新令牌：不透明随机串，仅存 sha256。family_id 串联一次登录后的轮换链，重用检测吊销整族。
CREATE TABLE IF NOT EXISTS iam_refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES iam_users(id) ON DELETE CASCADE,
    family_id UUID NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    parent_id UUID REFERENCES iam_refresh_tokens(id) ON DELETE SET NULL,
    replaced_by UUID REFERENCES iam_refresh_tokens(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','rotated','revoked')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_refresh_user ON iam_refresh_tokens(user_id);
CREATE INDEX IF NOT EXISTS idx_refresh_family ON iam_refresh_tokens(family_id);
CREATE INDEX IF NOT EXISTS idx_refresh_hash ON iam_refresh_tokens(token_hash);
