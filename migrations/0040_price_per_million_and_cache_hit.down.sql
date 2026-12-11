-- 回滚 0040：移除缓存命中价格与用量字段。
ALTER TABLE usage_ledger
    DROP COLUMN IF EXISTS cached_tokens;

ALTER TABLE model_price_versions
    DROP COLUMN IF EXISTS cached_price_per_1k;
