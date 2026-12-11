package algorithm

// LatencySample 是单模型的延迟历史样本（由 repository.StatsRepo 提供）。
type LatencySample struct {
	EWMAms  int64
	Samples int
}

// EstimateLatencyMs 返回候选的预期延迟：有历史数据用 EWMA，冷启动用策略默认值（TASK-P07-005）。
func EstimateLatencyMs(coldStartMs int64, s LatencySample) int64 {
	if s.Samples > 0 {
		return s.EWMAms
	}
	if coldStartMs > 0 {
		return coldStartMs
	}
	return 2000
}
