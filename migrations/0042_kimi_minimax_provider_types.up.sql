-- 新增 Kimi（月之暗面）与 MiniMax 各两种 Provider 类型：
-- kimi_payg / kimi_coding_plan：按量标准 API 与 Kimi Code 会员订阅，Key 与端点互不通用。
-- minimax_payg / minimax_m_plan：按量标准 API 与 M Plan 订阅，端点主机相同但 Key 计费身份不同。
-- Anthropic 协议由网关入站 /v1/messages 承接，出站统一走各平台 OpenAI 兼容端点。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan', 'aliyun_token_plan',
        'aliyun_coding_plan', 'aliyun_payg',
        'glm_payg', 'glm_coding_plan',
        'kimi_payg', 'kimi_coding_plan', 'minimax_payg', 'minimax_m_plan'
    ));
