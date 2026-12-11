-- Phase 07: AUTO 智能路由
-- 1) 扩展 router_decisions：候选明细、耗时、策略关联（README TASK-P07-010）
-- 2) 新表 routing_strategies：评分权重 / 预期输出 Token / 质量分等可配置策略（TASK-P07-011）

ALTER TABLE router_decisions
    ADD COLUMN IF NOT EXISTS tenant_id UUID,
    ADD COLUMN IF NOT EXISTS trace_id TEXT,
    ADD COLUMN IF NOT EXISTS prompt_summary TEXT,
    ADD COLUMN IF NOT EXISTS candidates JSONB NOT NULL DEFAULT '[]',
    ADD COLUMN IF NOT EXISTS strategy_id UUID,
    ADD COLUMN IF NOT EXISTS estimated_cost NUMERIC(20, 8),
    ADD COLUMN IF NOT EXISTS duration_ms INT;

CREATE INDEX IF NOT EXISTS idx_router_decisions_decided_at
    ON router_decisions (decided_at DESC);
CREATE INDEX IF NOT EXISTS idx_router_decisions_selected_model
    ON router_decisions (selected_model_id);

CREATE TABLE IF NOT EXISTS routing_strategies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    enabled BOOLEAN NOT NULL DEFAULT true,
    -- 评分权重：四维之和必须为 1
    weights JSONB NOT NULL DEFAULT '{"quality":0.4,"cost":0.3,"latency":0.2,"reliability":0.1}',
    -- 各复杂度等级的预期输出 Token（成本预测用）
    expected_output_tokens JSONB NOT NULL DEFAULT '{"simple":200,"medium":500,"complex":1500}',
    -- 每模型静态质量分（0-100），缺省用 60，P08 质量引擎接管后可移除
    quality_scores JSONB NOT NULL DEFAULT '{}',
    -- 无历史延迟数据时的冷启动估计
    latency_cold_start_ms INT NOT NULL DEFAULT 2000,
    -- 故障转移最多尝试的候选数
    max_candidates INT NOT NULL DEFAULT 3,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO routing_strategies (name) VALUES ('default')
ON CONFLICT (name) DO NOTHING;
