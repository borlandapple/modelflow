package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/modelflow/modelflow/internal/database"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

// ModelQualitySummary 是单模型的历史质量表现（TASK-P08-007，供路由评分回灌）。
type ModelQualitySummary struct {
	AvgScore       float64 `json:"avg_score"`
	Samples        int     `json:"samples"`
	Source         string  `json:"source,omitempty"`          // static | profile
	ProfileSamples int64   `json:"profile_samples,omitempty"` // P1-3
}

// HistoryWindow 是每个模型取样条数（与路由可靠性窗口一致的轻量默认）。
const HistoryWindow = 50

// ModelHistoryRepo 聚合 quality_results 为逐模型质量画像。
type ModelHistoryRepo struct {
	db *database.DB
}

func NewModelHistoryRepo(db *database.DB) *ModelHistoryRepo {
	return &ModelHistoryRepo{db: db}
}

// GetModelQualitySummary 返回最近 HistoryWindow 条内每个模型的平均质量分与样本数。
// 无记录的模型不出现在 map 中（调用方使用保守默认值）。
func (r *ModelHistoryRepo) GetModelQualitySummary(ctx context.Context) (map[string]ModelQualitySummary, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT model_id::text, COALESCE(AVG(score), 0), COUNT(*)::int
		FROM (
			SELECT model_id, score,
			       ROW_NUMBER() OVER (PARTITION BY model_id ORDER BY evaluated_at DESC) AS rn
			FROM quality_results
			WHERE model_id IS NOT NULL
		) t
		WHERE rn <= $1
		GROUP BY model_id
	`, HistoryWindow)
	if err != nil {
		return nil, fmt.Errorf("query model quality history: %w", err)
	}
	defer rows.Close()

	out := map[string]ModelQualitySummary{}
	for rows.Next() {
		var (
			id  string
			avg sql.NullFloat64
			cnt int
		)
		if err := rows.Scan(&id, &avg, &cnt); err != nil {
			return nil, fmt.Errorf("scan quality history: %w", err)
		}
		out[id] = ModelQualitySummary{AvgScore: avg.Float64, Samples: cnt, Source: "static"}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// P1-3：画像样本数达阈值时覆盖静态历史分（同模型取样本最多的画像）。
	profiles, err := r.db.QueryContext(ctx, `
		SELECT model_id::text, average_score::float8, sample_count
		FROM model_quality_profiles
		WHERE sample_count >= $1
		ORDER BY sample_count DESC, updated_at DESC`, qtypes.MinSamplesForRouting)
	if err != nil {
		// 迁移 0022 未应用时退回静态口径，不影响路由主链路。
		return out, nil
	}
	defer profiles.Close()
	seen := map[string]bool{}
	for profiles.Next() {
		var (
			id      string
			avg     float64
			samples int64
		)
		if err := profiles.Scan(&id, &avg, &samples); err != nil {
			return nil, fmt.Errorf("scan quality profile summary: %w", err)
		}
		if seen[id] { // 已按 sample_count 降序，保留样本最多的画像
			continue
		}
		seen[id] = true
		out[id] = ModelQualitySummary{
			AvgScore: avg, Samples: int(samples), Source: "profile", ProfileSamples: samples,
		}
	}
	return out, profiles.Err()
}
