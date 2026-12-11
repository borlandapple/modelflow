-- 回滚 0032：恢复 deepseek-chat 为默认云候选，停用 deepseek-v4-1-flash-261017。
UPDATE model_registry
SET enabled = true, updated_at = NOW()
WHERE provider_id = '00000000-0000-0000-0000-000000000011'
  AND external_model_id = 'deepseek-chat';

UPDATE model_registry
SET enabled = false, capabilities = '["chat"]'::jsonb, updated_at = NOW()
WHERE provider_id = '00000000-0000-0000-0000-000000000011'
  AND external_model_id = 'deepseek-v4-1-flash-261017';

DELETE FROM model_price_versions p
USING model_registry m
WHERE p.model_id = m.id
  AND m.provider_id = '00000000-0000-0000-0000-000000000011'
  AND m.external_model_id = 'deepseek-v4-1-flash-261017'
  AND p.version = 1;

UPDATE routing_strategies s
SET quality_scores = (s.quality_scores - new.id::text) || jsonb_build_object(old.id::text, 75.0),
    updated_at = NOW()
FROM model_registry old, model_registry new
WHERE s.name = 'default'
  AND old.provider_id = '00000000-0000-0000-0000-000000000011'
  AND old.external_model_id = 'deepseek-chat'
  AND new.provider_id = '00000000-0000-0000-0000-000000000011'
  AND new.external_model_id = 'deepseek-v4-1-flash-261017';

UPDATE routing_strategy_versions v
SET config = jsonb_set(v.config, '{quality_scores}', s.quality_scores)
FROM routing_strategies s
WHERE v.strategy_id = s.id AND v.version = 1 AND s.name = 'default';
