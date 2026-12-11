-- 回滚 0045：从 provider_type CHECK 约束移除 6 个按量付费类型。
-- 执行前请确保没有 volc_payg / siliconflow_payg / gemini_payg /
-- xai_payg / openrouter_payg / xiaomi_mimo_payg 类型的 Provider 记录。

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
