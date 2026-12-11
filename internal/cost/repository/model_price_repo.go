// Package repository 提供 Cost 模块的数据访问。
package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/modelflow/modelflow/internal/cost/types"
	"github.com/modelflow/modelflow/internal/database"
)

// ModelPriceRepo 负责 model_price_versions 的读写。
type ModelPriceRepo struct {
	db *database.DB
}

// NewModelPriceRepo 创建价格版本仓库。
func NewModelPriceRepo(db *database.DB) *ModelPriceRepo {
	return &ModelPriceRepo{db: db}
}

// ListByModel 返回某个模型的全部价格版本（按版本倒序）。
func (r *ModelPriceRepo) ListByModel(ctx context.Context, modelID string) ([]*types.ModelPrice, error) {
	const query = `
		SELECT id::text, model_id::text, version, input_price_per_1k, output_price_per_1k,
		       cached_price_per_1k, effective_from, effective_to, created_at
		FROM model_price_versions
		WHERE model_id = $1
		ORDER BY version DESC`

	rows, err := r.db.QueryContext(ctx, query, modelID)
	if err != nil {
		return nil, fmt.Errorf("list model_price_versions: %w", err)
	}
	defer rows.Close()

	var prices []*types.ModelPrice
	for rows.Next() {
		p, err := scanPrice(rows)
		if err != nil {
			return nil, err
		}
		prices = append(prices, p)
	}
	return prices, rows.Err()
}

// GetEffective 返回当前生效的价格版本；没有配置价格时返回 (nil, nil)。
// 本地模型可以没有价格记录，此时视为免费（费用为零）。
func (r *ModelPriceRepo) GetEffective(ctx context.Context, modelID string) (*types.ModelPrice, error) {
	const query = `
		SELECT id::text, model_id::text, version, input_price_per_1k, output_price_per_1k,
		       cached_price_per_1k, effective_from, effective_to, created_at
		FROM model_price_versions
		WHERE model_id = $1
		  AND effective_from <= NOW()
		  AND (effective_to IS NULL OR effective_to > NOW())
		ORDER BY version DESC
		LIMIT 1`

	row := r.db.QueryRowContext(ctx, query, modelID)
	p, err := scanPrice(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get effective price: %w", err)
	}
	return p, nil
}

// CreateVersion 新增一个价格版本（未配置缓存命中价）。
func (r *ModelPriceRepo) CreateVersion(ctx context.Context, modelID string, inputPrice, outputPrice float64) (*types.ModelPrice, error) {
	return r.CreateVersionWithCache(ctx, modelID, inputPrice, outputPrice, nil)
}

// CreateVersionWithCache 新增价格版本，可单独指定缓存命中价。
// cachedPrice 为 nil 表示未配置（计费时回退到输入价），显式 0 表示缓存免费。
// 版本号在事务内取 MAX(version)+1，保证价格变更历史不被覆盖。
func (r *ModelPriceRepo) CreateVersionWithCache(ctx context.Context, modelID string, inputPrice, outputPrice float64, cachedPrice *float64) (*types.ModelPrice, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin price tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var maxVersion int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM model_price_versions WHERE model_id = $1`,
		modelID).Scan(&maxVersion); err != nil {
		return nil, fmt.Errorf("query max price version: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE model_price_versions SET effective_to = NOW()
		 WHERE model_id = $1 AND effective_to IS NULL`, modelID); err != nil {
		return nil, fmt.Errorf("close previous price version: %w", err)
	}

	const insert = `
		INSERT INTO model_price_versions
			(model_id, version, input_price_per_1k, output_price_per_1k, cached_price_per_1k, effective_from)
		VALUES ($1, $2, $3, $4, $5, NOW())
		RETURNING id::text, model_id::text, version, input_price_per_1k, output_price_per_1k,
		          cached_price_per_1k, effective_from, effective_to, created_at`

	p, err := scanPrice(tx.QueryRowContext(ctx, insert, modelID, maxVersion+1, inputPrice, outputPrice, cachedPrice))
	if err != nil {
		return nil, fmt.Errorf("insert price version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit price version: %w", err)
	}
	return p, nil
}

// rowScanner 抽象 *sql.Row 与 *sql.Rows 的 Scan。
type rowScanner interface {
	Scan(dest ...any) error
}

func scanPrice(s rowScanner) (*types.ModelPrice, error) {
	p := &types.ModelPrice{}
	var effectiveTo sql.NullTime
	var cachedPrice sql.NullFloat64
	err := s.Scan(
		&p.ID, &p.ModelID, &p.Version, &p.InputPricePer1K, &p.OutputPricePer1K,
		&cachedPrice, &p.EffectiveFrom, &effectiveTo, &p.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if effectiveTo.Valid {
		t := effectiveTo.Time
		p.EffectiveTo = &t
	}
	if cachedPrice.Valid {
		v := cachedPrice.Float64
		p.CachedPricePer1K = &v
	}
	return p, nil
}
