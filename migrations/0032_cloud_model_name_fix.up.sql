-- 云候选模型名修正：火山方舟 OpenAI 兼容端点没有 deepseek-chat 这个模型名，
-- 实测 /api/v3/models 返回的是 deepseek-v4-1-flash-261017。此前复杂任务升云后
-- 上游返回 404 model_not_found，AUTO 链路直接失败。这里把默认云候选切到账号
-- 实测存在的模型；代码层同时把 model_not_found 纳入可切换错误，本地模型兜底。

-- 1. 停用不存在的云候选（保留行以维护历史 router_decisions 外键）
UPDATE model_registry
SET enabled = false, updated_at = NOW()
WHERE provider_id = '00000000-0000-0000-0000-000000000011'
  AND external_model_id = 'deepseek-chat';

-- 2. 启用账号实测存在的云候选（若注册表中已登记）
UPDATE model_registry
SET enabled = true, status = 'active', updated_at = NOW()
WHERE provider_id = '00000000-0000-0000-0000-000000000011'
  AND external_model_id = 'deepseek-v4-1-flash-261017'
  AND deleted_at IS NULL;

-- 2b. 能力标签：该模型在旧 seed 中只有 chat，会被代码类任务按 supports_code 硬过滤掉。
UPDATE model_registry
SET capabilities = '["code","tool_call","json_output"]'::jsonb, updated_at = NOW()
WHERE provider_id = '00000000-0000-0000-0000-000000000011'
  AND external_model_id = 'deepseek-v4-1-flash-261017'
  AND deleted_at IS NULL;

-- 3. 参考价格：新模型尚无价格时补一条（0.00027 / 0.00110 每 1K token）
INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
SELECT n.id, 1, 0.00027, 0.00110
FROM model_registry n
WHERE n.provider_id = '00000000-0000-0000-0000-000000000011'
  AND n.external_model_id = 'deepseek-v4-1-flash-261017'
  AND NOT EXISTS (SELECT 1 FROM model_price_versions p WHERE p.model_id = n.id);

-- 4. 路由质量分：把旧模型键迁到新模型；保留旧键以免影响尚未删除的历史策略。
UPDATE routing_strategies s
SET quality_scores = (s.quality_scores - old.id::text) || jsonb_build_object(new.id::text, 75.0),
    updated_at = NOW()
FROM model_registry old, model_registry new
WHERE s.name = 'default'
  AND old.provider_id = '00000000-0000-0000-0000-000000000011'
  AND old.external_model_id = 'deepseek-chat'
  AND new.provider_id = '00000000-0000-0000-0000-000000000011'
  AND new.external_model_id = 'deepseek-v4-1-flash-261017';

-- 5. 固化快照同步（与 seed_admin.sql 的 F2-14 处理一致）
UPDATE routing_strategy_versions v
SET config = jsonb_set(v.config, '{quality_scores}', s.quality_scores)
FROM routing_strategies s
WHERE v.strategy_id = s.id AND v.version = 1 AND s.name = 'default';
