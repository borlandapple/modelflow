-- 回滚 0034：删除本迁移为"原本无价格"的本地模型补的 version=1 的 0 价记录。
-- 对于原本已有价格、被本迁移归零的版本，原值无法自动还原（价格已被覆盖为 0），
-- 这是有意的取舍：本地推理成本本就应为 0，回滚只撤销"新增"部分，不伪造历史价格。
DELETE FROM model_price_versions v
USING model_registry m, provider_configs p
WHERE v.model_id = m.id
  AND v.version = 1
  AND v.input_price_per_1k = 0
  AND v.output_price_per_1k = 0
  AND p.id = m.provider_id
  AND p.provider_type = 'ollama'
  AND m.model_type = 'chat';
