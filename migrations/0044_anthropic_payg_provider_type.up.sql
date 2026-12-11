-- 新增 Anthropic 官方 API 按量付费 Provider 类型：anthropic_payg。
-- 与其余云 Provider 不同，出站使用 Anthropic 原生 Messages 协议
-- （POST /v1/messages，x-api-key + anthropic-version），不是 OpenAI 兼容端点。
-- 网关入站兼容端点 /v1/messages 与本类型相互独立。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan', 'aliyun_token_plan',
        'aliyun_coding_plan', 'aliyun_payg',
        'glm_payg', 'glm_coding_plan',
        'kimi_payg', 'kimi_coding_plan', 'minimax_payg', 'minimax_m_plan',
        'baidu_payg', 'baidu_token_plan', 'hunyuan_payg', 'hunyuan_token_plan',
        'anthropic_payg'
    ));
