-- M1 路由误判可观测闭环：决策结构化字段 + 人工纠正信号表。
--
-- 此前任务复杂度 score / 置信度只写进 decision_reason 文本与 slog，无法做 SQL 聚合；
-- 用户纠正（切换模型 / 重提请求）也没有任何落点。本迁移把两者落成结构化数据，
-- 作为后续路由在线学习（M2）的负反馈底座。

-- ---------- 1. router_decisions 结构化字段 ----------
ALTER TABLE router_decisions
    ADD COLUMN IF NOT EXISTS task_score NUMERIC(10,4),
    ADD COLUMN IF NOT EXISTS task_confidence NUMERIC(10,4),
    ADD COLUMN IF NOT EXISTS confidence_level TEXT,
    ADD COLUMN IF NOT EXISTS signal_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS signals JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS bandit_mode TEXT,
    ADD COLUMN IF NOT EXISTS bandit_score NUMERIC(10,4);

COMMENT ON COLUMN router_decisions.task_score IS '任务复杂度 8 维评分原始分（0-100），来自 ComplexityResult.Score';
COMMENT ON COLUMN router_decisions.task_confidence IS '任务复杂度评分置信度（0-1）';
COMMENT ON COLUMN router_decisions.confidence_level IS '置信度档位：very_low/low/medium/high';
COMMENT ON COLUMN router_decisions.signals IS '复杂度布尔信号明细（long_prompt/needs_code/multi_step/needs_json/needs_tools/needs_vision/input_tokens）';
COMMENT ON COLUMN router_decisions.bandit_mode IS 'M2 在线学习标记：explore / exploit / locked（NULL 表示未启用）';
COMMENT ON COLUMN router_decisions.bandit_score IS 'M2 在线学习 UCB/Thompson 分数，用于解释自动调权';

CREATE INDEX IF NOT EXISTS idx_router_decisions_confidence
    ON router_decisions (tenant_id, confidence_level, decided_at DESC);

-- ---------- 2. 人工纠正信号表 ----------
CREATE TABLE IF NOT EXISTS route_decision_feedback (
    id UUID PRIMARY KEY,
    decision_id UUID NOT NULL REFERENCES router_decisions(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL,
    correction_type TEXT NOT NULL CHECK (correction_type IN
        ('model_switch', 'request_retry', 'prompt_change', 'manual_review')),
    original_model_id UUID,
    corrected_model_id UUID,
    complexity TEXT,
    source TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('user', 'admin', 'quality', 'application')),
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE route_decision_feedback IS
    '路由决策被人工纠正的信号；model_switch/request_retry 计入误判率，manual_review 只作标注';

CREATE INDEX IF NOT EXISTS idx_rdf_tenant_created
    ON route_decision_feedback (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_rdf_decision
    ON route_decision_feedback (decision_id);
CREATE INDEX IF NOT EXISTS idx_rdf_complexity
    ON route_decision_feedback (tenant_id, complexity, created_at DESC);

-- ---------- 3. RLS 纵深防御（与应用账号 BYPASSRLS 无关） ----------
ALTER TABLE route_decision_feedback ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON route_decision_feedback;
CREATE POLICY tenant_isolation ON route_decision_feedback
    USING (rls_row_visible(tenant_id))
    WITH CHECK (rls_row_visible(tenant_id));
