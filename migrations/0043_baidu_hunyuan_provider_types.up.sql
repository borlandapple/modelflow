-- 新增百度千帆与腾讯云混元各两种 Provider 类型：
-- baidu_payg / baidu_token_plan：千帆按量标准 API 与 Token Plan 订阅，Key 与端点互不通用。
-- hunyuan_payg / hunyuan_token_plan：TokenHub 按量 API 与 Token Plan 订阅，Key 与额度互不通用。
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
        'kimi_payg', 'kimi_coding_plan', 'minimax_payg', 'minimax_m_plan',
        'baidu_payg', 'baidu_token_plan', 'hunyuan_payg', 'hunyuan_token_plan'
    ));
