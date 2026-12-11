package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/modelflow/modelflow/internal/auth/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// RoleRepo 读写 iam_roles + iam_role_permissions。
type RoleRepo struct {
	db *database.DB
}

func NewRoleRepo(db *database.DB) *RoleRepo {
	return &RoleRepo{db: db}
}

// ErrBuiltinRole 表示内置角色不可删除。
var ErrBuiltinRole = errors.New("builtin role cannot be modified")

func (r *RoleRepo) PermissionsFor(ctx context.Context, roleID string) ([]string, error) {
	if roleID == "" {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT permission FROM iam_role_permissions WHERE role_id = $1::uuid ORDER BY permission`, roleID)
	if err != nil {
		return nil, fmt.Errorf("query role permissions: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("scan permission: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *RoleRepo) scanRole(scan func(dest ...any) error) (*types.Role, error) {
	var (
		rl       types.Role
		tenantID sql.NullString
		desc     sql.NullString
	)
	err := scan(&rl.ID, &tenantID, &rl.Name, &desc, &rl.IsBuiltin, &rl.CreatedAt, &rl.UpdatedAt)
	if err != nil {
		return nil, err
	}
	rl.TenantID = tenantID.String
	rl.Description = desc.String
	return &rl, nil
}

const roleCols = `id::text, tenant_id::text, name, description, is_builtin, created_at, updated_at`

// List 返回内置角色 + 指定租户的自定义角色；tenantID 空只返回内置。
func (r *RoleRepo) List(ctx context.Context, tenantID string) ([]*types.Role, error) {
	query := `SELECT ` + roleCols + ` FROM iam_roles WHERE tenant_id IS NULL`
	var args []any
	if tenantID != "" {
		query += ` OR tenant_id = $1::uuid`
		args = append(args, tenantID)
	}
	query += ` ORDER BY is_builtin DESC, name`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()

	var out []*types.Role
	for rows.Next() {
		rl, err := r.scanRole(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		rl.Permissions, _ = r.PermissionsFor(ctx, rl.ID)
		out = append(out, rl)
	}
	return out, rows.Err()
}

// Get 返回角色（含权限）；不存在时 (nil, nil)。
func (r *RoleRepo) Get(ctx context.Context, id string) (*types.Role, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+roleCols+` FROM iam_roles WHERE id = $1::uuid`, id)
	rl, err := r.scanRole(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get role: %w", err)
	}
	rl.Permissions, _ = r.PermissionsFor(ctx, rl.ID)
	return rl, nil
}

// CreateInput 是创建自定义角色入参。
type CreateRoleInput struct {
	TenantID    string // 必填（自定义角色归属租户）
	Name        string
	Description string
	Permissions []string
}

// Create 建自定义角色（tenant 级）。
func (r *RoleRepo) Create(ctx context.Context, in *CreateRoleInput) (*types.Role, error) {
	if in.TenantID == "" {
		return nil, fmt.Errorf("tenant_id is required for custom roles")
	}
	id := idgen.New()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO iam_roles (id, tenant_id, name, description, is_builtin)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4, ''), false)`,
		id, in.TenantID, in.Name, in.Description)
	if err != nil {
		return nil, fmt.Errorf("insert role: %w", err)
	}
	if err := r.setPermissions(ctx, id, in.Permissions); err != nil {
		return nil, err
	}
	return r.Get(ctx, id)
}

// Update 改角色权限/描述（内置角色仅可改描述？——此处禁止改内置权限）。
func (r *RoleRepo) Update(ctx context.Context, id string, description *string, permissions *[]string) (*types.Role, error) {
	role, err := r.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, nil
	}
	if role.IsBuiltin && permissions != nil {
		return nil, ErrBuiltinRole
	}
	if description != nil {
		if _, err := r.db.ExecContext(ctx,
			`UPDATE iam_roles SET description = $2, updated_at = NOW() WHERE id = $1::uuid`, id, *description); err != nil {
			return nil, fmt.Errorf("update role description: %w", err)
		}
	}
	if permissions != nil {
		if err := r.setPermissions(ctx, id, *permissions); err != nil {
			return nil, err
		}
	}
	return r.Get(ctx, id)
}

// Delete 删除自定义角色；内置角色拒绝。仍被用户引用时返回外键错误。
func (r *RoleRepo) Delete(ctx context.Context, id string) (bool, error) {
	role, err := r.Get(ctx, id)
	if err != nil || role == nil {
		return false, err
	}
	if role.IsBuiltin {
		return false, ErrBuiltinRole
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM iam_roles WHERE id = $1::uuid`, id)
	if err != nil {
		return false, fmt.Errorf("delete role: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *RoleRepo) setPermissions(ctx context.Context, roleID string, perms []string) error {
	if _, err := r.db.ExecContext(ctx,
		`DELETE FROM iam_role_permissions WHERE role_id = $1::uuid`, roleID); err != nil {
		return fmt.Errorf("clear role permissions: %w", err)
	}
	for _, p := range perms {
		if p == "" {
			continue
		}
		if _, err := r.db.ExecContext(ctx,
			`INSERT INTO iam_role_permissions (role_id, permission) VALUES ($1::uuid, $2) ON CONFLICT DO NOTHING`,
			roleID, p); err != nil {
			return fmt.Errorf("insert role permission %s: %w", p, err)
		}
	}
	return nil
}

// RoleName 返回角色名（用于同步 iam_users.role 显示标签）。
func (r *RoleRepo) RoleName(ctx context.Context, id string) (string, error) {
	role, err := r.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if role == nil {
		return "", nil
	}
	return role.Name, nil
}
