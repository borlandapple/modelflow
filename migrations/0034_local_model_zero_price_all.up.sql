-- 本地模型成本统一初始化为 0：
-- 本地 ollama 推理不产生外部费用，所有本地 chat 模型的显式成本都应为 0，
-- 这样路由成本维度能稳定区分"本地免费 / 云端收费"，不会出现无价中性分或残留非零价。
--
-- 1) 已有价格记录的本地模型：把所有版本价格归零（账本已结算金额不受影响，
--    model_price_versions 只是价格定义，不是历史账本）。
-- 2) 无价格记录的本地模型（含停用、新建、同步进来的）：补 version=1 的 0 价。
-- 不限 enabled / deleted_at——归档与停用模型同样是本地模型，成本口径保持一致。

UPDATE model_price_versions v
SET input_price_per_1k = 0, output_price_per_1k = 0
FROM model_registry m
JOIN provider_configs p ON p.id = m.provider_id
WHERE v.model_id = m.id
  AND p.provider_type = 'ollama'
  AND m.model_type = 'chat'
  AND (v.input_price_per_1k <> 0 OR v.output_price_per_1k <> 0);

INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
SELECT m.id, 1, 0, 0
FROM model_registry m
JOIN provider_configs p ON p.id = m.provider_id
WHERE p.provider_type = 'ollama'
  AND m.model_type = 'chat'
  AND NOT EXISTS (SELECT 1 FROM model_price_versions v WHERE v.model_id = m.id);
