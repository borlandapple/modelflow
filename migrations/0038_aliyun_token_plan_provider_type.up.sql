-- 新增阿里云百炼 Token Plan Provider 类型。
-- 该套餐使用 sk-sp- 专属 Key 与独立 OpenAI 兼容端点，不能混用百炼按量/Coding Plan，
-- 因此作为独立 provider_type 注册，便于管理页预设端点与提示。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan', 'aliyun_token_plan'
    ));
