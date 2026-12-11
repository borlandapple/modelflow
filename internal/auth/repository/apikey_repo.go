package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelflow/modelflow/internal/auth/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// APIKeyRepo 读写 iam_api_keys。明文 key 仅在创建时返回一次，库中只存 sha256。
// 治理模型：key 必须归属一个用户（owner）；权限不再独立存储，授权时实时解析 owner 角色。
type APIKeyRepo struct {
	db *database.DB
}

func NewAPIKeyRepo(db *database.DB) *APIKeyRepo {
	return &APIKeyRepo{db: db}
}

// MaxKeysPerUser 是每个 owner 可用的 API Key 上限（active+disabled；revoked 不计）。
const MaxKeysPerUser = 2

// ErrQuotaExceeded 表示 owner 的 key 数量已达上限。
var ErrQuotaExceeded = errors.New("api key quota exceeded")

// HashKey 计算 API Key 的存储哈希。
func HashKey(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// generatePlaintext 生成 mf_<32hex> 形态的 API Key。
func generatePlaintext() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("gen api key: %w", err)
	}
	return "mf_" + hex.EncodeToString(b), nil
}

// CreateKeyInput 是创建 API Key 入参。UserID（owner）必填。
type CreateKeyInput struct {
	TenantID  string // 必须与 owner 租户一致（服务层负责推导）
	UserID    string // owner
	Name      string
	ExpiresAt *time.Time
}

// Create 生成并存储 API Key，返回明文（仅此一次）与记录。
func (r *APIKeyRepo) Create(ctx context.Context, in *CreateKeyInput) (string, *types.APIKey, error) {
	if in.UserID == "" {
		return "", nil, errors.New("owner user_id is required")
	}
	n, err := r.CountUsableByUser(ctx, in.UserID)
	if err != nil {
		return "", nil, err
	}
	if n >= MaxKeysPerUser {
		return "", nil, ErrQuotaExceeded
	}
	plaintext, err := generatePlaintext()
	if err != nil {
		return "", nil, err
	}
	id := idgen.New()
	// permissions 列不再作授权依据，存空数组（历史列语义退役）
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO iam_api_keys (id, tenant_id, user_id, name, key_hash, key_prefix, permissions, status, expires_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, '[]'::jsonb, 'active', $7)`,
		id, in.TenantID, in.UserID, in.Name, HashKey(plaintext), plaintext[:12], in.ExpiresAt)
	if err != nil {
		return "", nil, fmt.Errorf("insert api key: %w", err)
	}
	rec, err := r.Get(ctx, id)
	if err != nil {
		return "", nil, err
	}
	return plaintext, rec, nil
}

const apiKeyCols = `k.id::text, k.tenant_id::text, COALESCE(k.user_id::text, ''),  -- owner 可空：历史遗留或 owner 已删
	COALESCE(u.email, ''), COALESCE(u.full_name, ''),
	k.name, k.key_prefix, k.permissions, k.status, k.expires_at, k.last_used_at, k.created_at`

const apiKeyFrom = ` FROM iam_api_keys k LEFT JOIN iam_users u ON u.id = k.user_id`

func scanAPIKey(scan func(dest ...any) error) (*types.APIKey, error) {
	var (
		k         types.APIKey
		permsJSON []byte
		expiry    sql.NullTime
		lastUsed  sql.NullTime
	)
	err := scan(&k.ID, &k.TenantID, &k.UserID, &k.OwnerEmail, &k.OwnerName,
		&k.Name, &k.KeyPrefix, &permsJSON, &k.Status, &expiry, &lastUsed, &k.CreatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(permsJSON, &k.Permissions)
	if expiry.Valid {
		t := expiry.Time
		k.ExpiresAt = &t
	}
	if lastUsed.Valid {
		t := lastUsed.Time
		k.LastUsedAt = &t
	}
	return &k, nil
}

// Get 返回 API Key（不含 hash）；不存在时 (nil, nil)。
func (r *APIKeyRepo) Get(ctx context.Context, id string) (*types.APIKey, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+apiKeyCols+apiKeyFrom+` WHERE k.id = $1::uuid`, id)
	k, err := scanAPIKey(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return k, err
}

// ValidateHash 按明文 key 的哈希查找启用中的 key；无匹配返回 (nil, nil)。
// disabled / revoked / expired 均查不到（即时失效）。
func (r *APIKeyRepo) ValidateHash(ctx context.Context, plaintext string) (*types.APIKey, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+apiKeyCols+apiKeyFrom+`
		WHERE k.key_hash = $1 AND k.status = 'active'
		  AND (k.expires_at IS NULL OR k.expires_at > NOW())`, HashKey(plaintext))
	k, err := scanAPIKey(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("validate api key: %w", err)
	}
	return k, nil
}

// CountUsableByUser 统计 owner 名下占用配额的 key（F2-11）。
// 排除 revoked/expired 状态，以及 status='active' 但 expires_at 已过期（实际已失效）的 key，
// 避免过期 Key 永久占用 MaxKeysPerUser 配额。
func (r *APIKeyRepo) CountUsableByUser(ctx context.Context, userID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT count(*) FROM iam_api_keys
		 WHERE user_id = $1::uuid AND status IN ('active','disabled')
		   AND (expires_at IS NULL OR expires_at > NOW())`,
		userID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count api keys by user: %w", err)
	}
	return n, nil
}

// SetStatus 在 active ⇄ disabled 之间切换；revoked/expired 为终态不可变更。
// 返回 (是否更新成功, 当前状态, error)。
func (r *APIKeyRepo) SetStatus(ctx context.Context, id, status string) (bool, string, error) {
	if status != "active" && status != "disabled" {
		return false, "", errors.New("status must be active or disabled")
	}
	var cur string
	err := r.db.QueryRowContext(ctx, `SELECT status FROM iam_api_keys WHERE id = $1::uuid`, id).Scan(&cur)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("get api key status: %w", err)
	}
	if cur == "revoked" || cur == "expired" {
		return false, cur, fmt.Errorf("cannot transition from terminal status %q", cur)
	}
	if _, err := r.db.ExecContext(ctx,
		`UPDATE iam_api_keys SET status = $2, updated_at = NOW() WHERE id = $1::uuid`, id, status); err != nil {
		return false, cur, fmt.Errorf("set api key status: %w", err)
	}
	return true, status, nil
}

// TouchLastUsed 更新最后使用时间（best-effort）。
func (r *APIKeyRepo) TouchLastUsed(ctx context.Context, id string) {
	_, _ = r.db.ExecContext(ctx, `UPDATE iam_api_keys SET last_used_at = NOW() WHERE id = $1::uuid`, id)
}

// ListByTenant 返回租户下 API Key（含 owner 摘要，不含 hash）。
func (r *APIKeyRepo) ListByTenant(ctx context.Context, tenantID string) ([]*types.APIKey, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+apiKeyCols+apiKeyFrom+` WHERE k.tenant_id = $1::uuid ORDER BY k.created_at DESC`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	defer rows.Close()
	var out []*types.APIKey
	for rows.Next() {
		k, err := scanAPIKey(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan api key: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// ListByUser 返回 owner 名下全部 key（配额判断与 owner 视角列表用）。
func (r *APIKeyRepo) ListByUser(ctx context.Context, userID string) ([]*types.APIKey, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+apiKeyCols+apiKeyFrom+` WHERE k.user_id = $1::uuid ORDER BY k.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("list api keys by user: %w", err)
	}
	defer rows.Close()
	var out []*types.APIKey
	for rows.Next() {
		k, err := scanAPIKey(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan api key: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Revoke 吊销 API Key（终态）。
func (r *APIKeyRepo) Revoke(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE iam_api_keys SET status = 'revoked', updated_at = NOW() WHERE id = $1::uuid`, id)
	if err != nil {
		return false, fmt.Errorf("revoke api key: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Delete 永久删除一条已吊销的 API Key。
// 只允许 status='revoked'：活跃/禁用 key 必须先吊销，避免误删仍在使用的凭据。
// request_records.api_key_id 由外键 ON DELETE SET NULL 自动置空，历史请求记录保留。
func (r *APIKeyRepo) Delete(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM iam_api_keys WHERE id = $1::uuid AND status = 'revoked'`, id)
	if err != nil {
		return false, fmt.Errorf("delete api key: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RevokeAllForUser 吊销某 owner 的全部可用 key（用户生命周期联动：删用户时调用）。
func (r *APIKeyRepo) RevokeAllForUser(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE iam_api_keys SET status = 'revoked', updated_at = NOW()
		 WHERE user_id = $1::uuid AND status IN ('active','disabled')`, userID)
	if err != nil {
		return fmt.Errorf("revoke api keys for user: %w", err)
	}
	return nil
}
