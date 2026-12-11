package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelflow/modelflow/internal/database"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// StrategyRepo 读写 routing_strategies（TASK-P07-011）。
type StrategyRepo struct {
	db *database.DB
}

func NewStrategyRepo(db *database.DB) *StrategyRepo {
	return &StrategyRepo{db: db}
}

const strategySelect = `
	SELECT id::text, name, enabled, weights, expected_output_tokens, quality_scores,
	       latency_cold_start_ms, max_candidates, updated_at
	FROM routing_strategies `

func scanStrategy(scan func(dest ...any) error) (*rtypes.Strategy, error) {
	var (
		s           rtypes.Strategy
		weightsJSON []byte
		outputJSON  []byte
		qualityJSON []byte
	)
	if err := scan(&s.ID, &s.Name, &s.Enabled, &weightsJSON, &outputJSON,
		&qualityJSON, &s.LatencyColdStartMs, &s.MaxCandidates, &s.UpdatedAt); err != nil {
		return nil, err
	}
	s.Weights = rtypes.DefaultWeights()
	if err := json.Unmarshal(weightsJSON, &s.Weights); err != nil {
		return nil, fmt.Errorf("parse strategy weights: %w", err)
	}
	s.ExpectedOutputTokens = map[string]int{
		string(rtypes.ComplexityTrivial): rtypes.DefaultTrivialOutputTokens,
		string(rtypes.ComplexitySimple):  200,
		string(rtypes.ComplexityMedium):  500,
		string(rtypes.ComplexityComplex): 1500,
	}
	if err := json.Unmarshal(outputJSON, &s.ExpectedOutputTokens); err != nil {
		return nil, fmt.Errorf("parse expected_output_tokens: %w", err)
	}
	// P1-6：老策略快照缺 trivial key 时补齐，避免四级制回退到 medium 的 500。
	if _, ok := s.ExpectedOutputTokens[string(rtypes.ComplexityTrivial)]; !ok {
		s.ExpectedOutputTokens[string(rtypes.ComplexityTrivial)] = rtypes.DefaultTrivialOutputTokens
	}
	s.QualityScores = map[string]float64{}
	if err := json.Unmarshal(qualityJSON, &s.QualityScores); err != nil {
		return nil, fmt.Errorf("parse quality_scores: %w", err)
	}
	return &s, nil
}

// GetActive 返回最新的启用策略；无启用行时返回 (nil, nil)。
func (r *StrategyRepo) GetActive(ctx context.Context) (*rtypes.Strategy, error) {
	row := r.db.QueryRowContext(ctx, strategySelect+`
		WHERE enabled = true ORDER BY updated_at DESC LIMIT 1`)
	s, err := scanStrategy(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query active strategy: %w", err)
	}
	return s, nil
}

// List 返回全部策略。
func (r *StrategyRepo) List(ctx context.Context) ([]*rtypes.Strategy, error) {
	rows, err := r.db.QueryContext(ctx, strategySelect+"ORDER BY updated_at DESC")
	if err != nil {
		return nil, fmt.Errorf("query strategies: %w", err)
	}
	defer rows.Close()

	var out []*rtypes.Strategy
	for rows.Next() {
		s, err := scanStrategy(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan strategy: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetByID 返回指定策略；不存在时返回 (nil, nil)。
func (r *StrategyRepo) GetByID(ctx context.Context, id string) (*rtypes.Strategy, error) {
	row := r.db.QueryRowContext(ctx, strategySelect+"WHERE id = $1::uuid", id)
	s, err := scanStrategy(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query strategy %s: %w", id, err)
	}
	return s, nil
}

// Update 更新策略的可配置字段并返回新值。
func (r *StrategyRepo) Update(ctx context.Context, id string, in *rtypes.Strategy) (*rtypes.Strategy, error) {
	if err := ValidateWeights(in.Weights); err != nil {
		return nil, err
	}
	weightsJSON, err := json.Marshal(in.Weights)
	if err != nil {
		return nil, fmt.Errorf("marshal weights: %w", err)
	}
	outputJSON, err := json.Marshal(in.ExpectedOutputTokens)
	if err != nil {
		return nil, fmt.Errorf("marshal expected_output_tokens: %w", err)
	}
	qualityJSON, err := json.Marshal(in.QualityScores)
	if err != nil {
		return nil, fmt.Errorf("marshal quality_scores: %w", err)
	}

	row := r.db.QueryRowContext(ctx, `
		UPDATE routing_strategies
		SET enabled = $2, weights = $3::jsonb, expected_output_tokens = $4::jsonb,
		    quality_scores = $5::jsonb, latency_cold_start_ms = $6,
		    max_candidates = $7, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING id::text, name, enabled, weights, expected_output_tokens, quality_scores,
		          latency_cold_start_ms, max_candidates, updated_at`,
		id, in.Enabled, string(weightsJSON), string(outputJSON), string(qualityJSON),
		in.LatencyColdStartMs, in.MaxCandidates)

	s, err := scanStrategy(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.ErrNotFound, "routing strategy not found", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("update strategy: %w", err)
	}
	return s, nil
}

// ValidateWeights 校验权重：每项非负、至少一项为正、和为 1（容差 1e-6）。
func ValidateWeights(w rtypes.StrategyWeights) error {
	dims := []struct {
		name  string
		value float64
	}{
		{"quality", w.Quality}, {"cost", w.Cost}, {"latency", w.Latency}, {"reliability", w.Reliability},
	}
	sum := 0.0
	positive := false
	for _, d := range dims {
		if d.value < 0 {
			return apperrors.New(apperrors.ErrInvalidParam,
				fmt.Sprintf("weight %s must be >= 0, got %g", d.name, d.value), nil)
		}
		if d.value > 0 {
			positive = true
		}
		sum += d.value
	}
	if !positive {
		return apperrors.New(apperrors.ErrInvalidParam, "at least one weight must be positive", nil)
	}
	if diff := sum - 1.0; diff > 1e-6 || diff < -1e-6 {
		return apperrors.New(apperrors.ErrInvalidParam,
			fmt.Sprintf("weights must sum to 1.0, got %g", sum), nil)
	}
	return nil
}
