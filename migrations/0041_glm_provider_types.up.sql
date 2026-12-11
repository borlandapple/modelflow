-- 新增智谱 GLM 两种 Provider 类型：按量付费（标准 API）与 GLM Coding Plan 订阅。
-- 两者使用不同的 API Key 与 Base URL，额度互不通用，因此登记为独立类型。
-- 出站统一走智谱 OpenAI 兼容端点；Anthropic 协议由网关入站 /v1/messages 兼容层承接。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan', 'aliyun_token_plan',
        'aliyun_coding_plan', 'aliyun_payg',
        'glm_payg', 'glm_coding_plan'
    ));
