-- 回滚阿里云百炼 Token Plan Provider 类型。
-- 注意：执行前必须确保没有 provider_type='aliyun_token_plan' 的记录。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan'
    ));
