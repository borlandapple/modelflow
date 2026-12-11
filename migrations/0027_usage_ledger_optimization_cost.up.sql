-- P1-7：Usage Ledger 记录「因优化而额外产生的费用」。
-- 智能 Prompt 优化会调用 LLM 产生费用，必须与主调用成本分列，
-- 才能计算净收益 = 主调用毛节省 - 优化成本（口径见 docs/05-prompt/09）。
ALTER TABLE usage_ledger
    ADD COLUMN IF NOT EXISTS optimization_cost NUMERIC(20, 8) NOT NULL DEFAULT 0;

COMMENT ON COLUMN usage_ledger.optimization_cost IS
    'P1-7: 本次请求因 Prompt 优化额外产生的费用（智能优化调用费）；默认 0。';
