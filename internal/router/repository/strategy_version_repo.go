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
	"github.com/modelflow/modelflow/pkg/validate"
)

// StrategyVersionRepo 读写 routing_strategy_versions（P1-5）。
// 版本快照保存完整 Strategy JSON；publish 把快照写回 routing_strategies 生效，
// 旧 published 版本归档；回滚等价于 publish 一个历史版本。
type StrategyVersionRepo struct {
	db          *database.DB
	strategies  *StrategyRepo
}

func NewStrategyVersionRepo(db *database.DB, strategies *StrategyRepo) *StrategyVersionRepo {
	return &StrategyVersionRepo{db: db, strategies: strategies}
}

const versionSelect = `
	SELECT id::text, strategy_id::text, version, status, config,
	       COALESCE(note, ''), COALESCE(created_by, ''), created_at, published_at
	FROM routing_strategy_versions `

func scanVersion(scan func(dest ...any) error) (*rtypes.Strategy, error) {
	var (
		id, strategyID, status, note, createdBy string
		version                                 int
		configJSON                              []byte
		createdAt                               sql.NullTime
		publishedAt                             sql.NullTime
	)
	if err := scan(&id, &strategyID, &version, &status, &configJSON, &note, &createdBy, &createdAt, &publishedAt); err != nil {
		return nil, err
	}
	var s rtypes.Strategy
	if err := json.Unmarshal(configJSON, &s); err != nil {
		return nil, fmt.Errorf("parse strategy version snapshot: %w", err)
	}
	s.ID = strategyID
	s.Version = version
	s.Status = status
	if createdAt.Valid {
		s.CreatedAt = createdAt.Time
	}
	if publishedAt.Valid {
		t := publishedAt.Time
		s.PublishedAt = &t
	}
	return &s, nil
}

// List 返回策略的全部版本，按版本号倒序（最新在前）。
func (r *StrategyVersionRepo) List(ctx context.Context, strategyID string) ([]*rtypes.Strategy, error) {
	if !validate.IsUUID(strategyID) {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "strategy_id must be a UUID", nil)
	}
	rows, err := r.db.QueryContext(ctx, versionSelect+`
		WHERE strategy_id = $1::uuid ORDER BY version DESC`, strategyID)
	if err != nil {
		return nil, fmt.Errorf("query strategy versions: %w", err)
	}
	defer rows.Close()
	var out []*rtypes.Strategy
	for rows.Next() {
		s, err := scanVersion(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan strategy version: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Get 返回指定版本；不存在时返回 (nil, nil)。
func (r *StrategyVersionRepo) Get(ctx context.Context, strategyID string, version int) (*rtypes.Strategy, error) {
	row := r.db.QueryRowContext(ctx, versionSelect+`
		WHERE strategy_id = $1::uuid AND version = $2`, strategyID, version)
	s, err := scanVersion(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query strategy version %d: %w", version, err)
	}
	return s, nil
}

// GetPublished 返回当前生效（published）版本快照；无则返回 (nil, nil)。
func (r *StrategyVersionRepo) GetPublished(ctx context.Context, strategyID string) (*rtypes.Strategy, error) {
	row := r.db.QueryRowContext(ctx, versionSelect+`
		WHERE strategy_id = $1::uuid AND status = 'published' LIMIT 1`, strategyID)
	s, err := scanVersion(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query published strategy version: %w", err)
	}
	return s, nil
}

// CreateDraft 生成一个 draft 版本快照。版本号取当前最大值 +1。
// snapshot 必须是完整的 Strategy（由 handler 合并当前生效值后构造）。
func (r *StrategyVersionRepo) CreateDraft(ctx context.Context, strategyID string, snapshot *rtypes.Strategy, note, createdBy string) (*rtypes.Strategy, error) {
	if !validate.IsUUID(strategyID) {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "strategy_id must be a UUID", nil)
	}
	if err := ValidateWeights(snapshot.Weights); err != nil {
		return nil, err
	}
	configJSON, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("marshal strategy snapshot: %w", err)
	}

	var version int
	err = r.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) + 1 FROM routing_strategy_versions WHERE strategy_id = $1::uuid`,
		strategyID).Scan(&version)
	if err != nil {
		return nil, fmt.Errorf("next strategy version: %w", err)
	}

	var (
		id          string
		status      string
		createdAt   sql.NullTime
		publishedAt sql.NullTime
	)
	err = r.db.QueryRowContext(ctx, `
		INSERT INTO routing_strategy_versions (strategy_id, version, status, config, note, created_by)
		VALUES ($1::uuid, $2, 'draft', $3::jsonb, NULLIF($4, ''), NULLIF($5, ''))
		RETURNING id::text, status, created_at, published_at`,
		strategyID, version, string(configJSON), note, createdBy).
		Scan(&id, &status, &createdAt, &publishedAt)
	if err != nil {
		return nil, fmt.Errorf("insert strategy draft: %w", err)
	}

	out := *snapshot
	out.ID = strategyID
	out.Version = version
	out.Status = status
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	return &out, nil
}

// Publish 把指定版本写回 routing_strategies 生效，并把旧的 published 归档。
// 同一 version 重复 publish 幂等：仅刷新生效时间，不产生新版本。
func (r *StrategyVersionRepo) Publish(ctx context.Context, strategyID string, version int, actor string) (*rtypes.Strategy, error) {
	if !validate.IsUUID(strategyID) {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "strategy_id must be a UUID", nil)
	}
	snap, err := r.Get(ctx, strategyID, version)
	if err != nil {
		return nil, err
	}
	if snap == nil {
		return nil, apperrors.New(apperrors.ErrNotFound,
			fmt.Sprintf("strategy version %d not found", version), nil)
	}
	if err := ValidateWeights(snap.Weights); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin publish transaction: %w", err)
	}
	defer tx.Rollback()

	// 先归档旧的 published 版本，再发布目标版本（含旧版本回滚场景）。
	if _, err := tx.ExecContext(ctx, `
		UPDATE routing_strategy_versions
		SET status = 'archived'
		WHERE strategy_id = $1::uuid AND status = 'published' AND version <> $2`,
		strategyID, version); err != nil {
		return nil, fmt.Errorf("archive old published version: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE routing_strategy_versions
		SET status = 'published', published_at = NOW()
		WHERE strategy_id = $1::uuid AND version = $2`,
		strategyID, version); err != nil {
		return nil, fmt.Errorf("mark version published: %w", err)
	}

	// 写回主表（生效值），只更新可配置字段，不改名/ID。
	if err := ValidateWeights(snap.Weights); err != nil {
		return nil, err
	}
	weightsJSON, _ := json.Marshal(snap.Weights)
	outputJSON, _ := json.Marshal(snap.ExpectedOutputTokens)
	qualityJSON, _ := json.Marshal(snap.QualityScores)
	var updatedAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `
		UPDATE routing_strategies
		SET enabled = $2, weights = $3::jsonb, expected_output_tokens = $4::jsonb,
		    quality_scores = $5::jsonb, latency_cold_start_ms = $6,
		    max_candidates = $7, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING updated_at`, strategyID, snap.Enabled, string(weightsJSON),
		string(outputJSON), string(qualityJSON), snap.LatencyColdStartMs, snap.MaxCandidates).
		Scan(&updatedAt); err != nil {
		return nil, fmt.Errorf("apply strategy snapshot: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit publish: %w", err)
	}

	active, err := r.strategies.GetByID(ctx, strategyID)
	if err != nil {
		return nil, err
	}
	if active != nil {
		active.Version = version
		active.Status = "published"
		active.PublishedAt = snap.PublishedAt
		active.CreatedAt = snap.CreatedAt
	}
	_ = actor // 审计主体由 P0-2 审计中间件统一记录，此处保留参数供后续扩展
	return active, nil
}
