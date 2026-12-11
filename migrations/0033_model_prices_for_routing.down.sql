-- 回滚 0033：删除本次新增的版本 1 价格（不删除其他版本，避免误伤运维后续配置）。
DELETE FROM model_price_versions v
USING model_registry m, provider_configs p
WHERE v.model_id = m.id
  AND v.version = 1
  AND p.id = m.provider_id
  AND (
    (p.provider_type = 'ollama' AND m.model_type = 'chat')
    OR (p.id = '00000000-0000-0000-0000-000000000011'
        AND m.model_type = 'chat' AND m.external_model_id LIKE 'deepseek-%')
  );
