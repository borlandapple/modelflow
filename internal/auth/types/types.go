// Package types holds Auth domain types.
package types

import "time"

// User 是 iam_users 行（永不含 password_hash）。
type User struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenant_id"`
	Email            string     `json:"email"`
	FullName         string     `json:"full_name"`
	Role             string     `json:"role"` // 显示标签，与 role_id 指向的角色名同步
	RoleID           string     `json:"role_id"`
	Status           string     `json:"status"`
	TokensValidAfter time.Time  `json:"tokens_valid_after"`
	LastLoginAt      *time.Time `json:"last_login_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// UserView 是对外暴露的用户摘要（不含 tokens_valid_after 等内部字段）。
type UserView struct {
	ID       string `json:"id"`
	TenantID string `json:"tenant_id"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	RoleID   string `json:"role_id"`
	Status   string `json:"status"`
}

// View 从 User 生成。
func (u *User) View() *UserView {
	return &UserView{
		ID: u.ID, TenantID: u.TenantID, Email: u.Email, FullName: u.FullName,
		Role: u.Role, RoleID: u.RoleID, Status: u.Status,
	}
}

// LoginRequest 是登录入参。
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResult 是登录/刷新成功响应。
type LoginResult struct {
	AccessToken      string    `json:"access_token"`
	TokenType        string    `json:"token_type"`
	ExpiresIn        int64     `json:"expires_in"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresIn int64     `json:"refresh_expires_in"`
	User             *UserView `json:"user"`
}

// Claims 是 JWT 载荷。
type Claims struct {
	Subject   string `json:"sub"`
	TenantID  string `json:"tenant_id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	RoleID    string `json:"role_id"`
	Issuer    string `json:"iss"`
	Audience  string `json:"aud,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	ID        string `json:"jti"`
}

// Role 是 iam_roles 行 + 其权限集。
type Role struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"` // 空串表示内置（全局）
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsBuiltin   bool      `json:"is_builtin"`
	Permissions []string  `json:"permissions"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// APIKey 是 iam_api_keys 行（永不含 key_hash）。
// 治理模型：UserID 为 owner，权限实时继承 owner 角色；Permissions 列为历史遗留，不再作授权依据。
type APIKey struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenant_id"`
	UserID      string     `json:"user_id"`
	OwnerEmail  string     `json:"owner_email"`
	OwnerName   string     `json:"owner_name"`
	Name        string     `json:"name"`
	KeyPrefix   string     `json:"key_prefix"`
	Permissions []string   `json:"permissions"`
	Status      string     `json:"status"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// TenantView 是租户摘要。
type TenantView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Status string `json:"status"`
}
