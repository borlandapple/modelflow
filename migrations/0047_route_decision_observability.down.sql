-- 回滚 M1 路由误判可观测闭环。
DROP TABLE IF EXISTS route_decision_feedback;

DROP INDEX IF EXISTS idx_router_decisions_confidence;

ALTER TABLE router_decisions
    DROP COLUMN IF EXISTS bandit_score,
    DROP COLUMN IF EXISTS bandit_mode,
    DROP COLUMN IF EXISTS signals,
    DROP COLUMN IF EXISTS signal_count,
    DROP COLUMN IF EXISTS confidence_level,
    DROP COLUMN IF EXISTS task_confidence,
    DROP COLUMN IF EXISTS task_score;
