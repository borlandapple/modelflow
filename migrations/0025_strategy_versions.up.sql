-- P1-5：路由策略版本化（draft → publish，保留历史可回滚）
--
-- 每次 PUT /api/v1/routing/strategies/{id} 生成一个 draft 版本（快照），
-- POST .../publish 才把快照写回 routing_strategies 生效；
-- 历史版本可再次 publish 实现回滚，决策所需的全部配置都在快照内。

CREATE TABLE IF NOT EXISTS routing_strategy_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    strategy_id UUID NOT NULL REFERENCES routing_strategies(id) ON DELETE CASCADE,
    version INT NOT NULL CHECK (version >= 1),
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
    -- 完整策略快照（weights / expected_output_tokens / quality_scores / enabled 等）
    config JSONB NOT NULL,
    note TEXT,
    created_by TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    UNIQUE (strategy_id, version)
);

CREATE INDEX IF NOT EXISTS idx_strategy_versions_strategy_status
    ON routing_strategy_versions (strategy_id, status, version DESC);

-- 把现有策略作为 v1（published）种子写入，保证升级后立即可查询/回滚到当前配置。
INSERT INTO routing_strategy_versions (strategy_id, version, status, config, note)
SELECT id, 1, 'published',
       jsonb_build_object(
           'id', id::text, 'name', name, 'enabled', enabled,
           'weights', weights, 'expected_output_tokens', expected_output_tokens,
           'quality_scores', quality_scores, 'latency_cold_start_ms', latency_cold_start_ms,
           'max_candidates', max_candidates
       ),
       'migration: baseline of current active strategy'
FROM routing_strategies
ON CONFLICT (strategy_id, version) DO NOTHING;

COMMENT ON TABLE routing_strategy_versions IS
    'P1-5: 路由策略版本快照；draft→publish 两阶段，publish 历史版本即回滚。';
