-- 新增 6 个按量付费 Provider 类型（均为 OpenAI 兼容协议）：
--   volc_payg          火山方舟标准按量付费（/api/v3，与订阅套餐 Key 不通用）
--   siliconflow_payg   硅基流动按量付费
--   gemini_payg        Google Gemini 开放平台（OpenAI 兼容端点）
--   xai_payg           xAI Grok 按量付费
--   openrouter_payg    OpenRouter 聚合网关按量付费
--   xiaomi_mimo_payg   小米 MiMo 开放平台按量付费
-- 其余长尾服务商（Groq/Mistral/Together/讯飞星火/美团 LongCat/阶跃星辰/商汤/
-- 百川等）可直接用 openai_compatible 类型填官方端点与 Key，无需专用类型。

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
        'anthropic_payg',
        'volc_payg', 'siliconflow_payg', 'gemini_payg',
        'xai_payg', 'openrouter_payg', 'xiaomi_mimo_payg'
    ));
