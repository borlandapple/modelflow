package repository

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/modelflow/modelflow/internal/auth/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// TenantRepo 读写 iam_tenants。
type TenantRepo struct {
	db *database.DB
}

func NewTenantRepo(db *database.DB) *TenantRepo {
	return &TenantRepo{db: db}
}

// ErrSlugExists 表示租户 slug 已占用。
var ErrSlugExists = errors.New("tenant slug already exists")

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}$`)

// List 返回全部租户。
func (r *TenantRepo) List(ctx context.Context) ([]*types.TenantView, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id::text, name, slug, status FROM iam_tenants ORDER BY created_at`)
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}
	defer rows.Close()
	var out []*types.TenantView
	for rows.Next() {
		t := &types.TenantView{}
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.Status); err != nil {
			return nil, fmt.Errorf("scan tenant: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Create 建租户（slug 唯一）。
func (r *TenantRepo) Create(ctx context.Context, name, slug string) (*types.TenantView, error) {
	if !slugRe.MatchString(slug) {
		return nil, fmt.Errorf("invalid slug (must be lowercase alnum/dash, 2-39 chars)")
	}
	var dup bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM iam_tenants WHERE slug = $1)`, slug).Scan(&dup); err != nil {
		return nil, fmt.Errorf("check slug: %w", err)
	}
	if dup {
		return nil, ErrSlugExists
	}
	id := idgen.New()
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, name, slug, status) VALUES ($1::uuid, $2, $3, 'active')`,
		id, name, slug); err != nil {
		return nil, fmt.Errorf("insert tenant: %w", err)
	}
	return &types.TenantView{ID: id, Name: name, Slug: slug, Status: "active"}, nil
}

// Exists 报告租户是否存在。
func (r *TenantRepo) Exists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM iam_tenants WHERE id = $1::uuid)`, id).Scan(&ok)
	return ok, err
}
