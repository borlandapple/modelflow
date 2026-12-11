// Package repository 提供 Auth 模块的数据访问。
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/modelflow/modelflow/internal/auth/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// UserRepo 读写 iam_users（password_hash 仅在登录校验/创建/重置时涉及）。
type UserRepo struct {
	db *database.DB
}

func NewUserRepo(db *database.DB) *UserRepo {
	return &UserRepo{db: db}
}

const userCols = `id::text, tenant_id::text, email, full_name, role, role_id::text, status,
	tokens_valid_after, last_login_at, created_at`

func scanUserRow(scan func(dest ...any) error) (*types.User, error) {
	var (
		u         types.User
		lastLogin sql.NullTime
	)
	err := scan(&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.Role, &u.RoleID, &u.Status,
		&u.TokensValidAfter, &lastLogin, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		u.LastLoginAt = &t
	}
	return &u, nil
}

// getUserWithHash 内部使用：返回用户 + password_hash。
func (r *UserRepo) getUserWithHash(ctx context.Context, where string, arg any) (*types.User, string, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+userCols+`, password_hash FROM iam_users WHERE `+where, arg)
	var (
		u         types.User
		lastLogin sql.NullTime
		hash      string
	)
	err := row.Scan(&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.Role, &u.RoleID, &u.Status,
		&u.TokensValidAfter, &lastLogin, &u.CreatedAt, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("query user: %w", err)
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		u.LastLoginAt = &t
	}
	return &u, hash, nil
}

// GetByEmail 返回用户与 password_hash；不存在时 (nil, "", nil)。
func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*types.User, string, error) {
	return r.getUserWithHash(ctx, "email = $1", email)
}

// GetByID 返回用户与 password_hash；不存在时 (nil, "", nil)。
func (r *UserRepo) GetByID(ctx context.Context, id string) (*types.User, string, error) {
	return r.getUserWithHash(ctx, "id = $1::uuid", id)
}

func (r *UserRepo) getByIDNoHash(ctx context.Context, id string) (*types.User, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM iam_users WHERE id = $1::uuid`, id)
	u, err := scanUserRow(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

// GetUser 返回用户（不含 hash）；不存在时 (nil, nil)。
func (r *UserRepo) GetUser(ctx context.Context, id string) (*types.User, error) {
	return r.getByIDNoHash(ctx, id)
}

// SetPasswordHash 更新用户口令哈希（Argon2id 过渡：旧 bcrypt 首次登录成功后静默升级）。
// 口令未变，不触碰 tokens_valid_after；不影响已有 access/refresh 令牌。
func (r *UserRepo) SetPasswordHash(ctx context.Context, id, hash string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE iam_users SET password_hash = $2, updated_at = NOW() WHERE id = $1::uuid`, id, hash)
	if err != nil {
		return fmt.Errorf("update password hash: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("update password hash: user %s not found", id)
	}
	return nil
}

// Delete 硬删除用户（先清其 refresh 令牌由服务层负责）。返回是否删除。
func (r *UserRepo) Delete(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM iam_users WHERE id = $1::uuid`, id)
	if err != nil {
		return false, fmt.Errorf("delete user: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// CountActiveAdminsInTenant 统计某租户内启用状态的 admin 用户数（锁死保护）。
func (r *UserRepo) CountActiveAdminsInTenant(ctx context.Context, tenantID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `
		SELECT count(*) FROM iam_users u
		JOIN iam_roles ro ON ro.id = u.role_id
		WHERE u.tenant_id = $1::uuid AND u.status = 'active' AND ro.name = 'admin'`,
		tenantID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count admins: %w", err)
	}
	return n, nil
}

// ErrEmailExists 表示邮箱已被占用。
var ErrEmailExists = errors.New("email already exists")

// CreateUserInput 是创建用户入参。
type CreateUserInput struct {
	TenantID     string
	Email        string
	FullName     string
	RoleID       string
	PasswordHash string
	RoleLabel    string
}

// Create 插入用户；email 已存在返回 ErrEmailExists。
func (r *UserRepo) Create(ctx context.Context, in *CreateUserInput) (*types.User, error) {
	var dup bool
	if err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM iam_users WHERE email = $1)`, in.Email).Scan(&dup); err != nil {
		return nil, fmt.Errorf("check email existence: %w", err)
	}
	if dup {
		return nil, ErrEmailExists
	}
	id := idgen.New()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO iam_users (id, tenant_id, email, full_name, role, role_id, password_hash, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::uuid, $7, 'active')`,
		id, in.TenantID, in.Email, in.FullName, in.RoleLabel, in.RoleID, in.PasswordHash)
	if err != nil {
		return nil, fmt.Errorf("insert user: %w", err)
	}
	return r.getByIDNoHash(ctx, id)
}

// UserUpdate 是部分更新入参；nil 字段保持原值。
type UserUpdate struct {
	FullName  *string
	Status    *string
	RoleID    *string
	RoleLabel *string
}

// Update 更新用户字段并返回新值；不存在时 (nil, false, nil)。
// 改 status/role 后由调用方负责 BumpTokensValidAfter。
func (r *UserRepo) Update(ctx context.Context, id string, in *UserUpdate) (*types.User, bool, error) {
	var sets []string
	var args []any
	i := 1
	add := func(expr string, v any) {
		sets = append(sets, expr)
		args = append(args, v)
		i++
	}
	if in.FullName != nil {
		add(fmt.Sprintf("full_name = $%d", i), *in.FullName)
	}
	if in.Status != nil {
		add(fmt.Sprintf("status = $%d", i), *in.Status)
	}
	if in.RoleLabel != nil {
		add(fmt.Sprintf("role = $%d", i), *in.RoleLabel)
	}
	if in.RoleID != nil {
		add(fmt.Sprintf("role_id = $%d::uuid", i), *in.RoleID)
	}
	if len(sets) == 0 {
		u, err := r.getByIDNoHash(ctx, id)
		return u, u != nil, err
	}
	sets = append(sets, "updated_at = NOW()")

	query := `UPDATE iam_users SET ` + strings.Join(sets, ", ") +
		` WHERE id = $` + fmt.Sprint(i) + `::uuid RETURNING ` + userCols
	args = append(args, id)
	row := r.db.QueryRowContext(ctx, query, args...)
	u, err := scanUserRow(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("update user: %w", err)
	}
	return u, true, nil
}

// SetPassword 更新口令并立即使旧令牌失效（bump tokens_valid_after）。
// +1s 对齐：tv 推到下一秒边界，确保同秒内签发的旧令牌（iat==tv 秒）也被拒绝。
func (r *UserRepo) SetPassword(ctx context.Context, id, hash string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE iam_users SET password_hash = $2,
		 tokens_valid_after = date_trunc('second', NOW()) + interval '1 second', updated_at = NOW()
		 WHERE id = $1::uuid`,
		id, hash)
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	return nil
}

// BumpTokensValidAfter 使该用户所有已签发 JWT 立即失效（推到下一秒边界，见上）。
func (r *UserRepo) BumpTokensValidAfter(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE iam_users SET tokens_valid_after = date_trunc('second', NOW()) + interval '1 second',
		 updated_at = NOW() WHERE id = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("bump tokens_valid_after: %w", err)
	}
	return nil
}

// TouchLastLogin 更新最后登录时间（best-effort）。
func (r *UserRepo) TouchLastLogin(ctx context.Context, userID string) {
	_, _ = r.db.ExecContext(ctx,
		`UPDATE iam_users SET last_login_at = NOW(), updated_at = NOW() WHERE id = $1::uuid`, userID)
}

// ListByTenant 返回指定租户的用户（不含 hash）；tenantID 空返回全部。
func (r *UserRepo) ListByTenant(ctx context.Context, tenantID string) ([]*types.User, error) {
	query := `SELECT ` + userCols + ` FROM iam_users`
	var args []any
	if tenantID != "" {
		query += ` WHERE tenant_id = $1::uuid`
		args = append(args, tenantID)
	}
	query += ` ORDER BY created_at`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var out []*types.User
	for rows.Next() {
		u, err := scanUserRow(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// List 返回全部用户（兼容旧调用）。
func (r *UserRepo) List(ctx context.Context) ([]*types.User, error) {
	return r.ListByTenant(ctx, "")
}
