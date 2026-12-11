-- 移除实测不存在的本地示例模型。
-- qwen2.5:7b / llama3.1:8b 在实测 Ollama 中并不存在，seed_admin.sql 已不再写入；
-- 存量库按 0028 的软删除约定归档活跃行，保留 router_decisions / call_records 等历史外键引用。
-- 本地模型清单只以实测可拉取并成功调用的 qwen3.5:9b 为基准。

UPDATE model_registry
SET enabled = false,
    deleted_at = COALESCE(deleted_at, NOW()),
    updated_at = NOW()
WHERE provider_id = '00000000-0000-0000-0000-000000000010'
  AND external_model_id IN ('qwen2.5:7b', 'llama3.1:8b')
  AND deleted_at IS NULL;
