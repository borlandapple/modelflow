package repository

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/modelflow/modelflow/internal/database"
)

// EWMAAlpha 是延迟 EWMA 平滑系数（README TASK-P07-005）。
const EWMAAlpha = 0.3

const (
	// latencyOutlierMultiplier：单条样本超过同模型中位数该倍数时按上限截断。
	// 推理模型未关 thinking 的历史请求（如 48s）会严重污染 EWMA，
	// 使路由延迟维度把本地模型错判为"慢"，简单任务因此首选云模型。
	latencyOutlierMultiplier = 3.0
	// latencyOutlierMinMs：裁剪上限的绝对下限。
	// 避免 mock 等几十毫秒级模型因倍数关系被误裁（它们的 3×中位数仍很小）。
	latencyOutlierMinMs = 5000
)

// ModelStats 是单个模型的历史表现（来自 call_records）。
type ModelStats struct {
	LatencyEWMAms  int64 // 最近成功调用的延迟 EWMA（毫秒）
	LatencySamples int   // 参与 EWMA 的样本数，0 表示冷启动
	// SuccessRate 最近样本窗内的成功率 0-1；ReliabilitySamples=0 表示冷启动。
	SuccessRate        float64
	ReliabilitySamples int
}

// StatsRepo 从 call_records 聚合每模型延迟 EWMA 与成功率，供评分使用。
type StatsRepo struct {
	db *database.DB
}

func NewStatsRepo(db *database.DB) *StatsRepo {
	return &StatsRepo{db: db}
}

// latencyWindow / reliabilityWindow 是每个模型各自取样条数。
const (
	latencyWindow     = 20
	reliabilityWindow = 50
	statsLookback     = 14 * 24 * time.Hour
)

// clipLatencyOutliers 用中位数做 Winsor 化：超过 max(中位数×3, 5s) 的样本按上限计。
// 中位数不受少量极端值影响；这样既保留真实慢请求信号，又避免一次 thinking 未关的
// 48 秒调用把后续 1~4 秒的正常请求延迟预测抬高一个数量级。
func clipLatencyOutliers(values []int64) []int64 {
	if len(values) == 0 {
		return values
	}
	sorted := make([]int64, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	median := sorted[len(sorted)/2]
	limit := int64(float64(median) * latencyOutlierMultiplier)
	if limit < latencyOutlierMinMs {
		limit = latencyOutlierMinMs
	}
	out := make([]int64, len(values))
	for i, ms := range values {
		if ms > limit {
			out[i] = limit
		} else {
			out[i] = ms
		}
	}
	return out
}

// GetModelStats 返回全部模型近 14 天的表现统计。
// 延迟取最近 20 条成功调用（由旧到新做 EWMA），可靠性取最近 50 条的成功率。
func (r *StatsRepo) GetModelStats(ctx context.Context) (map[string]ModelStats, error) {
	// rn=1 为最新；按 rn DESC 输出即由旧到新，供 EWMA 顺序迭代。
	rows, err := r.db.QueryContext(ctx, `
		SELECT model_id::text, latency_ms FROM (
			SELECT model_id, latency_ms,
			       ROW_NUMBER() OVER (PARTITION BY model_id ORDER BY started_at DESC) AS rn
			FROM call_records
			WHERE status = 'succeeded' AND latency_ms IS NOT NULL AND started_at > $1
		) t
		WHERE rn <= $2
		ORDER BY model_id, rn DESC
	`, time.Now().Add(-statsLookback), latencyWindow)
	if err != nil {
		return nil, fmt.Errorf("query latency stats: %w", err)
	}
	defer rows.Close()

	stats := make(map[string]ModelStats)
	// 先收集每个模型的延迟样本（由旧到新），做异常值裁剪后再算 EWMA。
	samples := make(map[string][]int64)
	for rows.Next() {
		var modelID string
		var ms int64
		if err := rows.Scan(&modelID, &ms); err != nil {
			return nil, fmt.Errorf("scan latency row: %w", err)
		}
		samples[modelID] = append(samples[modelID], ms)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for modelID, values := range samples {
		clipped := clipLatencyOutliers(values)
		var ewma int64
		for i, ms := range clipped {
			if i == 0 {
				ewma = ms
			} else {
				ewma = int64(EWMAAlpha*float64(ms) + (1-EWMAAlpha)*float64(ewma))
			}
		}
		stats[modelID] = ModelStats{
			LatencyEWMAms:  ewma,
			LatencySamples: len(clipped),
		}
	}

	srows, err := r.db.QueryContext(ctx, `
		SELECT model_id::text,
		       COUNT(*) FILTER (WHERE status = 'succeeded')::int,
		       COUNT(*)::int
		FROM (
			SELECT model_id, status,
			       ROW_NUMBER() OVER (PARTITION BY model_id ORDER BY started_at DESC) AS rn
			FROM call_records
			WHERE started_at > $1
		) t
		WHERE rn <= $2
		GROUP BY model_id
	`, time.Now().Add(-statsLookback), reliabilityWindow)
	if err != nil {
		return nil, fmt.Errorf("query reliability stats: %w", err)
	}
	defer srows.Close()

	for srows.Next() {
		var modelID string
		var ok, total int
		if err := srows.Scan(&modelID, &ok, &total); err != nil {
			return nil, fmt.Errorf("scan reliability row: %w", err)
		}
		s := stats[modelID]
		if total > 0 {
			s.SuccessRate = float64(ok) / float64(total)
			s.ReliabilitySamples = total
			stats[modelID] = s
		}
	}
	return stats, srows.Err()
}
