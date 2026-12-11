-- Seed data for development environment
-- WARNING: Development only! Use strong passwords in production.

-- Default tenant
-- 说明：所有带固定 UUID 的 INSERT 统一用无目标 ON CONFLICT DO NOTHING，
-- 这样主键、slug/email/(tenant,name) 等任一唯一键冲突都跳过，重放真正幂等。
-- 若指定单一冲突目标，历史数据里同 ID 但其它列被改过时仍会主键冲突（启动失败）。
INSERT INTO iam_tenants (id, name, slug, status)
VALUES ('00000000-0000-0000-0000-000000000001', 'Default', 'default', 'active')
ON CONFLICT DO NOTHING;

-- Default admin user (password: admin123) — dev only! 生产请用 scripts/gen-password-hash 生成强口令（Argon2id）。
-- role_id 指向内置 admin 角色（0013 seed）。
INSERT INTO iam_users (id, tenant_id, email, password_hash, full_name, role, role_id, status)
VALUES (
    '00000000-0000-0000-0000-000000000002',
    '00000000-0000-0000-0000-000000000001',
    'admin@modelflow.local',
    '$argon2id$v=19$m=65536,t=3,p=2$hwwAhY//tYOEteZrnrcnHg$KkfScQLAtO/R6Lu1fGZlePUepjw1g6p32ZQjIT6AB5U',
    'System Admin',
    'admin',
    '00000000-0000-0000-0000-0000000000a1',
    'active'
)
ON CONFLICT DO NOTHING;

-- Default API key（明文仅开发用途：mf_dev_key_2f9c8a7e1b4d6a0c3e5f7a9b1c3d5e7f；key_hash=sha256(明文)）
INSERT INTO iam_api_keys (id, tenant_id, user_id, name, key_hash, key_prefix, permissions, status)
VALUES (
    '00000000-0000-0000-0000-000000000003',
    '00000000-0000-0000-0000-000000000001',
    '00000000-0000-0000-0000-000000000002',
    'Default Dev Key',
    '9b94e294711598595a1da1705041422c5a80addd1ef5812d8af1bfa197af0776',
    'mf_dev_key',
    '["chat","admin","provider","model","router","prompt","quality","cost","budget"]',
    'active'
)
ON CONFLICT DO NOTHING;

-- Ollama provider (enabled)
INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, description, enabled)
VALUES (
    '00000000-0000-0000-0000-000000000010',
    '00000000-0000-0000-0000-000000000001',
    'Ollama Local',
    'ollama',
    'http://localhost:11434',
    'Local Ollama inference server',
    true
)
ON CONFLICT DO NOTHING;

-- OpenAI Compatible provider (disabled - requires credentials)
INSERT INTO provider_configs (id, tenant_id, name, provider_type, base_url, description, enabled)
VALUES (
    '00000000-0000-0000-0000-000000000011',
    '00000000-0000-0000-0000-000000000001',
    'OpenAI Compatible (Demo)',
    'openai_compatible',
    'https://api.deepseek.com',
    'Demo OpenAI-compatible provider',
    false
)
ON CONFLICT DO NOTHING;

-- Sample models
-- 2026-11-27: 本地模型只登记实测可从 Ollama 拉取并成功调用的 qwen3.5:9b；
-- qwen2.5:7b / llama3.1:8b 实测本机不存在，已从种子移除，存量库由 0035 迁移归档。
-- 火山方舟 OpenAI 兼容端点没有 deepseek-chat 这个模型名（实测返回 model_not_found）；
-- 默认启用账号实测存在的 deepseek-v4-1-flash-261017 并配好价格/质量分。Provider 默认停用，
-- 配好凭据并启用后，复杂任务升云（MOMELFLOW_FEATURE_COMPLEXITY_CLOUD）会把它作为 Top1，
-- 本地 qwen3.5:9b 作为质量升级备选。云候选 404 时 AUTO 链路自动切换本地，不会 500。
INSERT INTO model_registry (tenant_id, provider_id, external_model_id, display_name, context_window, capabilities, enabled)
VALUES
    ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000010', 'qwen3.5:9b', 'Qwen 3.5 (9B, local)', 128000, '["code","tool_call","json_output"]', true),
    ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000011', 'deepseek-v4-1-flash-261017', 'DeepSeek V4.1 Flash (cloud)', 1048576, '["code","tool_call","json_output"]', true),
    ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000011', 'gpt-4o-mini', 'GPT-4o Mini (cloud)', 128000, '["code","tool_call","json_output","vision"]', false)
ON CONFLICT DO NOTHING;

-- 本地模型 0 价（已知免费）：让路由成本维度能区分"本地免费 / 云端收费"，
-- 无价格记录时 CostPredictor 会把成本维记中性满分，简单任务也会按质量分首选云模型。
-- 所有本地 chat 模型成本统一为 0；新建/同步进来的模型由代码层自动补 0 价。
INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
SELECT m.id, 1, 0, 0
FROM model_registry m
JOIN provider_configs p ON p.id = m.provider_id
WHERE p.provider_type = 'ollama' AND m.model_type = 'chat'
  AND NOT EXISTS (SELECT 1 FROM model_price_versions v WHERE v.model_id = m.id);

-- deepseek-v4-1-flash-261017 参考价格（DeepSeek 官方口径换算到每 1K token，可按需调整）
INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
SELECT id, 1, 0.00027, 0.00110
FROM model_registry
WHERE provider_id = '00000000-0000-0000-0000-000000000011' AND external_model_id = 'deepseek-v4-1-flash-261017'
  AND NOT EXISTS (SELECT 1 FROM model_price_versions p WHERE p.model_id = model_registry.id);

-- 云模型质量分高于本地默认值 60，复杂任务提高质量权重时更容易胜出。
-- 注意：历史上同一个 external_model_id 可能同时存在归档行与活跃行，
-- 标量子查询会返回多行导致 seed 失败；这里按活跃行聚合成一个 jsonb 对象，空集时写空对象，保证幂等。
UPDATE routing_strategies
SET quality_scores = quality_scores || COALESCE(
        (
            SELECT jsonb_object_agg(id::text, 75.0)
            FROM model_registry
            WHERE provider_id = '00000000-0000-0000-0000-000000000011'
              AND external_model_id = 'deepseek-v4-1-flash-261017'
              AND deleted_at IS NULL
        ),
        '{}'::jsonb
    ),
    updated_at = NOW()
WHERE name = 'default';

-- F2-14：seed 在 0025 之后运行时，0025 固化的 v1 快照仍是旧质量分；
-- 同步刷新 v1 快照的 quality_scores，避免回滚 v1 丢失 deepseek 质量分。
UPDATE routing_strategy_versions v
SET config = jsonb_set(v.config, '{quality_scores}', s.quality_scores)
FROM routing_strategies s
WHERE v.strategy_id = s.id AND v.version = 1 AND s.name = 'default';

-- Budget account
INSERT INTO budget_accounts (tenant_id, monthly_limit, current_balance, reserved_amount)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    1000.00000000,
    1000.00000000,
    0
)
ON CONFLICT (tenant_id) DO NOTHING;
