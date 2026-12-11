-- 修复成本维度失效：此前本地 qwen3.5:9b 与火山 deepseek-v4-1-flash-* 都没有价格，
-- CostPredictor 把"无价格"当成 known=true/cost=0，成本维全记中性满分，
-- 导致 trivial 简单任务也按质量分首选云模型。这里给启用模型配显式价格：
--   · 本地 ollama 模型 0 价（已知免费，成本维 100 分）
--   · 火山 OpenAI 兼容模型按公开参考价配 0.00027/0.00110 USD per 1K token（成本维按相对价格归一）
-- 有价格记录后 GetEffective 返回非 nil，预算/账本与路由成本口径一致。

INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
SELECT m.id, 1, 0, 0
FROM model_registry m
JOIN provider_configs p ON p.id = m.provider_id
WHERE p.provider_type = 'ollama'
  AND m.model_type = 'chat'
  AND m.enabled = true
  AND m.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM model_price_versions v WHERE v.model_id = m.id);

INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
SELECT m.id, 1, 0.00027, 0.00110
FROM model_registry m
JOIN provider_configs p ON p.id = m.provider_id
WHERE p.id = '00000000-0000-0000-0000-000000000011'
  AND m.model_type = 'chat'
  AND m.external_model_id LIKE 'deepseek-%'
  AND m.enabled = true
  AND m.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM model_price_versions v WHERE v.model_id = m.id);
