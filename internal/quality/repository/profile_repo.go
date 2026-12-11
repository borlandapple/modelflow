package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	qtypes "github.com/modelflow/modelflow/internal/quality/types"
)

// ProfileWindow 是画像刷新时回溯的最近样本数（滑动窗口）。
const ProfileWindow = 100

// DevTenantID 与 QualityResultRepo / 其他管理接口的默认开发租户保持一致。
const DevTenantID = "00000000-0000-0000-0000-000000000001"

// Profile 是一份按租户/模型/任务类型/复杂度切分的模型质量画像（P1-3）。
type Profile struct {
	ID                string             `json:"id"`
	TenantID          string             `json:"tenant_id"`
	ModelID           string             `json:"model_id"`
	TaskType          string             `json:"task_type"`
	Complexity        string             `json:"complexity"`
	SampleCount       int64              `json:"sample_count"`
	PassCount         int64              `json:"pass_count"`
	WarningCount      int64              `json:"warning_count"`
	FailureCount      int64              `json:"failure_count"`
	InconclusiveCount int64              `json:"inconclusive_count"`
	AverageScore      float64            `json:"average_score"`
	PassRate          float64            `json:"pass_rate"`
	FailureRate       float64            `json:"failure_rate"`
	Confidence        float64            `json:"confidence"`
	DimensionWeights  map[string]float64 `json:"dimension_weights"`
	ProfileVersion    string             `json:"profile_version"`
	WindowStart       *time.Time         `json:"window_start,omitempty"`
	WindowEnd         *time.Time         `json:"window_end,omitempty"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

// ProfileFilter 是画像查询条件；TenantID 必填，防止跨租户读取。
type ProfileFilter struct {
	TenantID   string
	ModelID    string
	TaskType   string
	Complexity string
	Limit      int
	Offset     int
}

// ProfileRepo 读写 model_quality_profiles。
type ProfileRepo struct {
	db *database.DB
}

func NewProfileRepo(db *database.DB) *ProfileRepo {
	return &ProfileRepo{db: db}
}

const profileSelect = `
	SELECT id::text, tenant_id::text, model_id::text, task_type, complexity,
	       sample_count, pass_count, warning_count, failure_count, inconclusive_count,
	       average_score::float8, pass_rate::float8, failure_rate::float8, confidence::float8,
	       dimension_weights, profile_version, window_start, window_end, updated_at`

func scanProfile(scan func(dest ...any) error) (*Profile, error) {
	var p Profile
	var weights []byte
	var ws, we sql.NullTime
	if err := scan(&p.ID, &p.TenantID, &p.ModelID, &p.TaskType, &p.Complexity,
		&p.SampleCount, &p.PassCount, &p.WarningCount, &p.FailureCount, &p.InconclusiveCount,
		&p.AverageScore, &p.PassRate, &p.FailureRate, &p.Confidence,
		&weights, &p.ProfileVersion, &ws, &we, &p.UpdatedAt); err != nil {
		return nil, err
	}
	if len(weights) > 0 {
		_ = json.Unmarshal(weights, &p.DimensionWeights)
	}
	if ws.Valid {
		p.WindowStart = &ws.Time
	}
	if we.Valid {
		p.WindowEnd = &we.Time
	}
	return &p, nil
}

// Get 读取精确匹配的画像；不存在返回 (nil, nil)。
func (r *ProfileRepo) Get(ctx context.Context, tenantID, modelID, taskType, complexity string) (*Profile, error) {
	rows, err := r.db.QueryContext(ctx, profileSelect+`
		FROM model_quality_profiles
		WHERE tenant_id = $1::uuid AND model_id = $2::uuid
		  AND task_type = $3 AND complexity = $4
		ORDER BY updated_at DESC LIMIT 1`, tenantID, modelID, taskType, complexity)
	if err != nil {
		return nil, fmt.Errorf("get quality profile: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	p, err := scanProfile(rows.Scan)
	if err != nil {
		return nil, fmt.Errorf("scan quality profile: %w", err)
	}
	return p, nil
}

// List 返回租户内画像（管理端 /api/v1/quality/profiles）。
func (r *ProfileRepo) List(ctx context.Context, f ProfileFilter) ([]*Profile, error) {
	if f.TenantID == "" {
		return nil, errors.New("quality profile list requires tenant_id")
	}
	var conds []string
	var args []any
	i := 1
	add := func(cond, val string) {
		conds = append(conds, fmt.Sprintf(cond, i))
		args = append(args, val)
		i++
	}
	add("tenant_id = $%d::uuid", f.TenantID)
	if f.ModelID != "" {
		add("model_id = $%d::uuid", f.ModelID)
	}
	if f.TaskType != "" {
		add("task_type = $%d", f.TaskType)
	}
	if f.Complexity != "" {
		add("complexity = $%d", f.Complexity)
	}
	limit := 50
	if f.Limit > 0 && f.Limit <= 200 {
		limit = f.Limit
	}
	args = append(args, limit, f.Offset)
	rows, err := r.db.QueryContext(ctx, profileSelect+`
		FROM model_quality_profiles WHERE `+strings.Join(conds, " AND ")+
		` ORDER BY updated_at DESC LIMIT $`+fmt.Sprint(i)+` OFFSET $`+fmt.Sprint(i+1), args...)
	if err != nil {
		return nil, fmt.Errorf("list quality profiles: %w", err)
	}
	defer rows.Close()
	var out []*Profile
	for rows.Next() {
		p, err := scanProfile(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan quality profile: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpdateWeights 创建或覆盖画像的维度权重（管理员调优入口）。样本统计不变。
func (r *ProfileRepo) UpdateWeights(ctx context.Context, tenantID, modelID, taskType, complexity string,
	weights map[string]float64) (*Profile, error) {
	normalized, ok := qtypes.NormalizeDimensionWeights(weights)
	if !ok {
		return nil, errors.New("invalid dimension_weights: all weights must be positive and known")
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("marshal dimension weights: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO model_quality_profiles (
			id, tenant_id, model_id, task_type, complexity, dimension_weights, profile_version, updated_at)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3, $4, $5::jsonb, 'v1', NOW())
		ON CONFLICT (tenant_id, model_id, task_type, complexity, profile_version)
		DO UPDATE SET dimension_weights = EXCLUDED.dimension_weights, updated_at = NOW()`,
		tenantID, modelID, taskType, complexity, string(b))
	if err != nil {
		return nil, fmt.Errorf("update quality profile weights: %w", err)
	}
	return r.Get(ctx, tenantID, modelID, taskType, complexity)
}

// Refresh 从最近 ProfileWindow 条 quality_results 重算画像（幂等，可重复执行）。
// 画像更新由 Worker 异步执行；无样本时保留既有画像，不写入伪造统计。
func (r *ProfileRepo) Refresh(ctx context.Context, tenantID, modelID, taskType, complexity string) (*Profile, error) {
	current, err := r.Get(ctx, tenantID, modelID, taskType, complexity)
	if err != nil {
		return nil, err
	}
	weights := qtypes.DefaultDimensionWeights(taskType)
	if current != nil && len(current.DimensionWeights) > 0 {
		if w, ok := qtypes.NormalizeDimensionWeights(current.DimensionWeights); ok {
			weights = w
		}
	}
	b, err := json.Marshal(weights)
	if err != nil {
		return nil, fmt.Errorf("marshal dimension weights: %w", err)
	}

	var samples, pass, warn, fail, incon int64
	var avg sql.NullFloat64
	var start, end sql.NullTime
	err = r.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE passed),
		       COUNT(*) FILTER (WHERE passed AND failure_category = 'PARTIAL_OK'),
		       COUNT(*) FILTER (WHERE NOT passed AND failure_category <> 'UNKNOWN'),
		       COUNT(*) FILTER (WHERE failure_category = 'UNKNOWN'),
		       COALESCE(AVG(score), 0), MIN(evaluated_at), MAX(evaluated_at)
		FROM (
			SELECT passed, score, failure_category, evaluated_at,
			       ROW_NUMBER() OVER (ORDER BY evaluated_at DESC) AS rn
			FROM quality_results
			WHERE tenant_id = $1::uuid AND model_id = $2::uuid
			  AND task_type = $3 AND complexity = $4
		) t WHERE rn <= $5`, tenantID, modelID, taskType, complexity, ProfileWindow).Scan(
		&samples, &pass, &warn, &fail, &incon, &avg, &start, &end)
	if err != nil {
		return nil, fmt.Errorf("aggregate quality profile: %w", err)
	}
	if samples == 0 {
		return current, nil
	}

	passRate := float64(pass) / float64(samples)
	failureRate := float64(fail) / float64(samples)
	confidence := float64(samples) / float64(samples+qtypes.MinSamplesForRouting)
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO model_quality_profiles (
			id, tenant_id, model_id, task_type, complexity,
			sample_count, pass_count, warning_count, failure_count, inconclusive_count,
			average_score, pass_rate, failure_rate, confidence,
			dimension_weights, profile_version, window_start, window_end, updated_at)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3, $4,
		        $5, $6, $7, $8, $9, $10, $11, $12, $13,
		        $14::jsonb, 'v1', $15, $16, NOW())
		ON CONFLICT (tenant_id, model_id, task_type, complexity, profile_version) DO UPDATE SET
			sample_count = EXCLUDED.sample_count,
			pass_count = EXCLUDED.pass_count,
			warning_count = EXCLUDED.warning_count,
			failure_count = EXCLUDED.failure_count,
			inconclusive_count = EXCLUDED.inconclusive_count,
			average_score = EXCLUDED.average_score,
			pass_rate = EXCLUDED.pass_rate,
			failure_rate = EXCLUDED.failure_rate,
			confidence = EXCLUDED.confidence,
			dimension_weights = EXCLUDED.dimension_weights,
			window_start = EXCLUDED.window_start,
			window_end = EXCLUDED.window_end,
			updated_at = NOW()`,
		tenantID, modelID, taskType, complexity,
		samples, pass, warn, fail, incon, avg.Float64, passRate, failureRate, confidence,
		string(b), nullableTime(start), nullableTime(end))
	if err != nil {
		return nil, fmt.Errorf("upsert quality profile: %w", err)
	}
	return r.Get(ctx, tenantID, modelID, taskType, complexity)
}

func nullableTime(t sql.NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time
}
