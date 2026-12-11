-- ============================================================
-- Migration 0040: 价格单位兼容与缓存命中计费
-- - model_price_versions.cached_price_per_1k：缓存命中输入单价，NULL 表示
--   未单独配置（按普通输入价计费），显式 0 表示缓存命中免费。
-- - usage_ledger.cached_tokens：上游返回的缓存命中输入 Token 数，
--   是 input_tokens 的子集，计入 input_cost 但按缓存价核算。
-- 内部价格口径仍为「每 1K Token」，每 1M 报价在 API/UI 层自动换算。
-- ============================================================

ALTER TABLE model_price_versions
    ADD COLUMN IF NOT EXISTS cached_price_per_1k NUMERIC(20, 8);

ALTER TABLE usage_ledger
    ADD COLUMN IF NOT EXISTS cached_tokens BIGINT NOT NULL DEFAULT 0;
