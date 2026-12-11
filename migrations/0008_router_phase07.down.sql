DROP TABLE IF EXISTS routing_strategies;

DROP INDEX IF EXISTS idx_router_decisions_selected_model;
DROP INDEX IF EXISTS idx_router_decisions_decided_at;

ALTER TABLE router_decisions
    DROP COLUMN IF EXISTS duration_ms,
    DROP COLUMN IF EXISTS estimated_cost,
    DROP COLUMN IF EXISTS strategy_id,
    DROP COLUMN IF EXISTS candidates,
    DROP COLUMN IF EXISTS prompt_summary,
    DROP COLUMN IF EXISTS trace_id,
    DROP COLUMN IF EXISTS tenant_id;
