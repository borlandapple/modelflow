-- P1-6：复杂度四级制（trivial/simple/medium/complex）
-- 0001_init 中 router_decisions.complexity_level 的 CHECK 只有三级，
-- 放宽为四级，允许记录 trivial 决策。

ALTER TABLE router_decisions
    DROP CONSTRAINT IF EXISTS router_decisions_complexity_level_check;

ALTER TABLE router_decisions
    ADD CONSTRAINT router_decisions_complexity_level_check
    CHECK (complexity_level IN ('trivial', 'simple', 'medium', 'complex'));

-- 策略快照中的 expected_output_tokens 是 JSONB（无 CHECK），无需迁移；
-- scanStrategy 会在读取时为老策略补齐 trivial=80。
