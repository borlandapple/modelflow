-- 回滚 0041：移除 glm_payg / glm_coding_plan。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan', 'aliyun_token_plan',
        'aliyun_coding_plan', 'aliyun_payg'
    ));
