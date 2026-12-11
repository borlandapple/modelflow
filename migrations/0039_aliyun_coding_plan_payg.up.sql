-- 新增阿里云百炼 Coding Plan 与按量付费两种 Provider 类型。
-- Coding Plan：固定月费订阅，套餐专属 Key（sk-sp-）与独立端点。
-- 按量付费：后付费，百炼 API Key（sk-）与地域相关端点。
-- 三者（Token Plan / Coding Plan / 按量付费）的 Key 与 Base URL 互不通用。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan', 'aliyun_token_plan',
        'aliyun_coding_plan', 'aliyun_payg'
    ));
