-- 回滚：恢复为 0038 的 Provider 类型集合。
-- 注意：若库中存在 aliyun_coding_plan / aliyun_payg 的 Provider，需先删除或改类型，否则约束校验失败。

ALTER TABLE provider_configs
    DROP CONSTRAINT IF EXISTS provider_configs_provider_type_check;

ALTER TABLE provider_configs
    ADD CONSTRAINT provider_configs_provider_type_check
    CHECK (provider_type IN (
        'ollama', 'openai', 'deepseek', 'openai_compatible',
        'volc_agent_plan', 'volc_coding_plan', 'aliyun_token_plan'
    ));
