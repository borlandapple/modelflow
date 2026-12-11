ALTER TABLE router_decisions
    DROP CONSTRAINT IF EXISTS router_decisions_complexity_level_check;

ALTER TABLE router_decisions
    ADD CONSTRAINT router_decisions_complexity_level_check
    CHECK (complexity_level IN ('simple', 'medium', 'complex'));
