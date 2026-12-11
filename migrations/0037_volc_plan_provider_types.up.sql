-- 新增火山方舟订阅制 Provider 类型：Agent Plan / Coding Plan。
-- 两者均走 OpenAI 兼容 /v3 端点，但使用套餐专属 API Key，故与通用 openai_compatible 区分。
-- PostgreSQL 无法直接 ALTER CHECK 约束，先 DROP 再按已知名称重建。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan'
    ));
