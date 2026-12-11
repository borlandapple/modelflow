package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// RefreshRepo 管理 iam_refresh_tokens（不透明令牌，仅存 sha256）。
type RefreshRepo struct {
	db *database.DB
}

func NewRefreshRepo(db *database.DB) *RefreshRepo {
	return &RefreshRepo{db: db}
}

// RefreshRecord 是刷新令牌行。
type RefreshRecord struct {
	ID        string
	UserID    string
	FamilyID  string
	Status    string // active | rotated | revoked
	ExpiresAt time.Time
}

// GeneratePlaintext 生成不透明 refresh 令牌（64 hex）。
func GenerateRefreshPlaintext() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("gen refresh token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Issue 存储一条 active 刷新令牌（hash 入库），返回行 id。
func (r *RefreshRepo) Issue(ctx context.Context, userID, familyID, shaHex string, expiresAt time.Time) (string, error) {
	id := idgen.New()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO iam_refresh_tokens (id, user_id, family_id, token_hash, status, expires_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'active', $5)`,
		id, userID, familyID, shaHex, expiresAt)
	if err != nil {
		return "", fmt.Errorf("insert refresh token: %w", err)
	}
	return id, nil
}

// GetByHash 按令牌哈希查记录；不存在时 (nil, nil)。
func (r *RefreshRepo) GetByHash(ctx context.Context, shaHex string) (*RefreshRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id::text, user_id::text, family_id::text, status, expires_at
		FROM iam_refresh_tokens WHERE token_hash = $1`, shaHex)
	rec := &RefreshRecord{}
	err := row.Scan(&rec.ID, &rec.UserID, &rec.FamilyID, &rec.Status, &rec.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query refresh token: %w", err)
	}
	return rec, nil
}

// MarkRotated 标记当前令牌为 rotated 并记录替换者（同 family）。
func (r *RefreshRepo) MarkRotated(ctx context.Context, id, replacedBy string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE iam_refresh_tokens SET status = 'rotated', replaced_by = $2::uuid
		WHERE id = $1::uuid`, id, replacedBy)
	if err != nil {
		return fmt.Errorf("mark refresh rotated: %w", err)
	}
	return nil
}

// RevokeFamily 吊销整个轮换族（重用检测触发）。
func (r *RefreshRepo) RevokeFamily(ctx context.Context, familyID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE iam_refresh_tokens SET status = 'revoked', revoked_at = NOW()
		WHERE family_id = $1::uuid AND status <> 'revoked'`, familyID)
	if err != nil {
		return fmt.Errorf("revoke refresh family: %w", err)
	}
	return nil
}

// RevokeAllForUser 吊销某用户全部刷新令牌（登出/禁用）。
func (r *RefreshRepo) RevokeAllForUser(ctx context.Context, userID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE iam_refresh_tokens SET status = 'revoked', revoked_at = NOW()
		WHERE user_id = $1::uuid AND status = 'active'`, userID)
	if err != nil {
		return fmt.Errorf("revoke refresh for user: %w", err)
	}
	return nil
}

// NewFamilyID 生成新的轮换族 id。
func NewFamilyID() string { return idgen.New() }
