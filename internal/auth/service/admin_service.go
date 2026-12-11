package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/modelflow/modelflow/internal/auth/repository"
	atypes "github.com/modelflow/modelflow/internal/auth/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// AdminService 编排用户/角色/API Key/租户的管理操作，并在敏感变更时吊销令牌。
type AdminService struct {
	users     *repository.UserRepo
	roles     *repository.RoleRepo
	apikeys   *repository.APIKeyRepo
	tenants   *repository.TenantRepo
	refreshes *repository.RefreshRepo
}

func NewAdminService(users *repository.UserRepo, roles *repository.RoleRepo,
	apikeys *repository.APIKeyRepo, tenants *repository.TenantRepo, refreshes *repository.RefreshRepo) *AdminService {
	return &AdminService{users: users, roles: roles, apikeys: apikeys, tenants: tenants, refreshes: refreshes}
}

// ---- 用户 ----

// Caller 是执行管理操作的身份，用于租户隔离与锁死保护。
type Caller struct {
	UserID          string
	TenantID        string
	IsPlatformAdmin bool // 拥有 tenant:switch（跨租户）
}

// resolveTargetUser 取目标用户并校验调用者是否有权操作（同租户，或平台管理员跨租户）。
func (s *AdminService) resolveTargetUser(ctx context.Context, caller Caller, userID string) (*atypes.User, error) {
	if !caller.IsPlatformAdmin && caller.TenantID == "" {
		return nil, apperrors.New(apperrors.ErrForbidden, "caller has no tenant scope", nil)
	}
	u, err := s.users.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "user not found", nil)
	}
	if !caller.IsPlatformAdmin && u.TenantID != caller.TenantID {
		return nil, apperrors.New(apperrors.ErrForbidden, "cannot manage user in another tenant", nil)
	}
	return u, nil
}

// roleValidForTenant 角色必须是内置（tenant NULL）或属于目标租户。
func (s *AdminService) roleValidForTenant(ctx context.Context, roleID, tenantID string) (*atypes.Role, error) {
	role, err := s.roles.Get(ctx, roleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "role_id does not exist", nil)
	}
	if role.TenantID != "" && role.TenantID != tenantID {
		return nil, apperrors.New(apperrors.ErrForbidden, "role does not belong to target tenant", nil)
	}
	return role, nil
}

// ListUsers 返回指定租户用户视图列表。
func (s *AdminService) ListUsers(ctx context.Context, tenantID string) ([]*atypes.UserView, error) {
	list, err := s.users.ListByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*atypes.UserView, 0, len(list))
	for _, u := range list {
		out = append(out, u.View())
	}
	return out, nil
}

// GetUser 返回单个用户视图（带租户隔离）。
func (s *AdminService) GetUser(ctx context.Context, caller Caller, userID string) (*atypes.UserView, error) {
	u, err := s.resolveTargetUser(ctx, caller, userID)
	if err != nil {
		return nil, err
	}
	return u.View(), nil
}

// UpdateProfile 改用户姓名（不涉及角色/状态，故不吊销令牌）。
func (s *AdminService) UpdateProfile(ctx context.Context, caller Caller, userID string, fullName *string) (*atypes.UserView, error) {
	if _, err := s.resolveTargetUser(ctx, caller, userID); err != nil {
		return nil, err
	}
	u, found, err := s.users.Update(ctx, userID, &repository.UserUpdate{FullName: fullName})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperrors.New(apperrors.ErrNotFound, "user not found", nil)
	}
	return u.View(), nil
}

type CreateUserInput struct {
	Email    string
	FullName string
	RoleID   string
	Password string
	TenantID string
}

// CreateUser 创建用户；校验邮箱格式、角色归属、目标租户与调用者权限。
func (s *AdminService) CreateUser(ctx context.Context, caller Caller, in *CreateUserInput) (*atypes.UserView, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !emailRe.MatchString(email) {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "invalid email format", nil)
	}
	// 目标租户：默认调用者租户；非平台管理员不得指定他租户
	targetTenant := caller.TenantID
	if in.TenantID != "" && in.TenantID != caller.TenantID {
		if !caller.IsPlatformAdmin {
			return nil, apperrors.New(apperrors.ErrForbidden, "cannot create user in another tenant", nil)
		}
		targetTenant = in.TenantID
	}
	if ok, err := s.tenants.Exists(ctx, targetTenant); err != nil {
		return nil, err
	} else if !ok {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "target tenant does not exist", nil)
	}
	role, err := s.roleValidForTenant(ctx, in.RoleID, targetTenant)
	if err != nil {
		return nil, err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	u, err := s.users.Create(ctx, &repository.CreateUserInput{
		TenantID: targetTenant, Email: email, FullName: in.FullName,
		RoleID: role.ID, PasswordHash: hash, RoleLabel: role.Name,
	})
	if errors.Is(err, repository.ErrEmailExists) {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "email already exists", nil)
	}
	if err != nil {
		return nil, err
	}
	return u.View(), nil
}

// AssignRole 变更角色并吊销旧令牌；保护最后一个可用 admin。
func (s *AdminService) AssignRole(ctx context.Context, caller Caller, userID, roleID string) (*atypes.UserView, error) {
	target, err := s.resolveTargetUser(ctx, caller, userID)
	if err != nil {
		return nil, err
	}
	role, err := s.roleValidForTenant(ctx, roleID, target.TenantID)
	if err != nil {
		return nil, err
	}
	// 若目标当前是 active admin 且即将失去 admin，需保证不是最后一个 admin
	if target.Role == "admin" && target.Status == "active" && role.Name != "admin" {
		if err := s.guardNotLastAdmin(ctx, target); err != nil {
			return nil, err
		}
	}
	u, found, err := s.users.Update(ctx, userID, &repository.UserUpdate{
		RoleID: &role.ID, RoleLabel: &role.Name,
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperrors.New(apperrors.ErrNotFound, "user not found", nil)
	}
	_ = s.users.BumpTokensValidAfter(ctx, userID)
	return u.View(), nil
}

// SetStatus 启用/禁用用户；禁 self、保护最后 admin，禁用即下线。
func (s *AdminService) SetStatus(ctx context.Context, caller Caller, userID, status string) (*atypes.UserView, error) {
	if status != "active" && status != "disabled" {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "status must be active or disabled", nil)
	}
	target, err := s.resolveTargetUser(ctx, caller, userID)
	if err != nil {
		return nil, err
	}
	if status == "disabled" {
		if userID == caller.UserID {
			return nil, apperrors.New(apperrors.ErrInvalidParam, "cannot disable your own account", nil)
		}
		if target.Role == "admin" && target.Status == "active" {
			if err := s.guardNotLastAdmin(ctx, target); err != nil {
				return nil, err
			}
		}
	}
	u, found, err := s.users.Update(ctx, userID, &repository.UserUpdate{Status: &status})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperrors.New(apperrors.ErrNotFound, "user not found", nil)
	}
	if status == "disabled" {
		_ = s.users.BumpTokensValidAfter(ctx, userID)
		_ = s.refreshes.RevokeAllForUser(ctx, userID)
	}
	return u.View(), nil
}

// ResetPassword 管理员重置口令，强制该用户全局下线。
func (s *AdminService) ResetPassword(ctx context.Context, caller Caller, userID, newPassword string) error {
	if _, err := s.resolveTargetUser(ctx, caller, userID); err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.users.SetPassword(ctx, userID, hash); err != nil {
		return apperrors.New(apperrors.ErrNotFound, "user not found", err)
	}
	_ = s.refreshes.RevokeAllForUser(ctx, userID)
	return nil
}

// DeleteUser 硬删除用户；禁删自己，保护最后 admin，清理会话。
func (s *AdminService) DeleteUser(ctx context.Context, caller Caller, userID string) error {
	target, err := s.resolveTargetUser(ctx, caller, userID)
	if err != nil {
		return err
	}
	if userID == caller.UserID {
		return apperrors.New(apperrors.ErrInvalidParam, "cannot delete your own account", nil)
	}
	if target.Role == "admin" && target.Status == "active" {
		if err := s.guardNotLastAdmin(ctx, target); err != nil {
			return err
		}
	}
	_ = s.refreshes.RevokeAllForUser(ctx, userID)
	_ = s.apikeys.RevokeAllForUser(ctx, userID) // key 生命周期随用户
	ok, err := s.users.Delete(ctx, userID)
	if err != nil {
		return err
	}
	if !ok {
		return apperrors.New(apperrors.ErrNotFound, "user not found", nil)
	}
	return nil
}

// guardNotLastAdmin 若目标租户只剩这一个 active admin，则禁止该破坏性操作。
func (s *AdminService) guardNotLastAdmin(ctx context.Context, target *atypes.User) error {
	n, err := s.users.CountActiveAdminsInTenant(ctx, target.TenantID)
	if err != nil {
		return err
	}
	if n <= 1 {
		return apperrors.New(apperrors.ErrInvalidParam,
			"cannot remove/demote the last active admin of this tenant (lockout protection)", nil)
	}
	return nil
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// ChangeOwnPassword 用户自助改密（校验旧口令），改后全局下线。
func (s *AdminService) ChangeOwnPassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	u, hash, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if u == nil {
		return apperrors.New(apperrors.ErrUnauthorized, "account unavailable", nil)
	}
	if !CheckPassword(hash, oldPassword) {
		return apperrors.New(apperrors.ErrUnauthorized, "current password incorrect", nil)
	}
	newHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.users.SetPassword(ctx, userID, newHash); err != nil {
		return err
	}
	_ = s.refreshes.RevokeAllForUser(ctx, userID)
	return nil
}

// ---- 角色 ----

func (s *AdminService) ListRoles(ctx context.Context, tenantID string) ([]*atypes.Role, error) {
	return s.roles.List(ctx, tenantID)
}

func (s *AdminService) CreateRole(ctx context.Context, tenantID, name, description string, perms []string) (*atypes.Role, error) {
	if strings.TrimSpace(name) == "" {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "role name is required", nil)
	}
	if err := validatePerms(perms); err != nil {
		return nil, err
	}
	return s.roles.Create(ctx, &repository.CreateRoleInput{
		TenantID: tenantID, Name: name, Description: description, Permissions: perms,
	})
}

func (s *AdminService) UpdateRole(ctx context.Context, roleID string, description *string, perms *[]string) (*atypes.Role, error) {
	if perms != nil {
		if err := validatePerms(*perms); err != nil {
			return nil, err
		}
	}
	rl, err := s.roles.Update(ctx, roleID, description, perms)
	if errors.Is(err, repository.ErrBuiltinRole) {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "builtin role permissions cannot be modified", nil)
	}
	if err != nil {
		return nil, err
	}
	if rl == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "role not found", nil)
	}
	return rl, nil
}

func (s *AdminService) DeleteRole(ctx context.Context, roleID string) error {
	ok, err := s.roles.Delete(ctx, roleID)
	if errors.Is(err, repository.ErrBuiltinRole) {
		return apperrors.New(apperrors.ErrInvalidParam, "builtin role cannot be deleted", nil)
	}
	if err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	if !ok {
		return apperrors.New(apperrors.ErrNotFound, "role not found", nil)
	}
	return nil
}

// ---- API Key ----
// 治理模型：key 归属 owner 用户；权限实时继承 owner 角色；owner 每人名下最多
// MaxKeysPerUser 把可用 key；生命周期随用户（删用户即吊销其 key）。

// CreateAPIKey 为 owner 创建 key。owner 默认为调用者本人；
// 指定他人须平台管理员。租户由 owner 推导，权限不随请求体传入（继承 owner 角色）。
func (s *AdminService) CreateAPIKey(ctx context.Context, caller Caller, name, ownerID string) (string, *atypes.APIKey, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		ownerID = caller.UserID
	}
	if ownerID != caller.UserID && !caller.IsPlatformAdmin {
		return "", nil, apperrors.New(apperrors.ErrForbidden, "platform admin required to issue key for another user", nil)
	}
	owner, _, err := s.users.GetByID(ctx, ownerID)
	if err != nil {
		return "", nil, err
	}
	if owner == nil || owner.Status != "active" {
		return "", nil, apperrors.New(apperrors.ErrInvalidParam, "owner user not found or disabled", nil)
	}
	plaintext, rec, err := s.apikeys.Create(ctx, &repository.CreateKeyInput{
		TenantID: owner.TenantID, UserID: owner.ID, Name: name,
	})
	if errors.Is(err, repository.ErrQuotaExceeded) {
		return "", nil, apperrors.New(apperrors.ErrInvalidParam, fmt.Sprintf(
			"owner already has %d api keys (max %d); revoke one first",
			repository.MaxKeysPerUser, repository.MaxKeysPerUser), err)
	}
	if err != nil {
		return "", nil, err
	}
	return plaintext, rec, nil
}

// ListAPIKeys 返回租户下 key 列表。
func (s *AdminService) ListAPIKeys(ctx context.Context, tenantID string) ([]*atypes.APIKey, error) {
	return s.apikeys.ListByTenant(ctx, tenantID)
}

// assertKeyTenant 校验 key 属于调用者可管理的租户（平台管理员不限）。
func (s *AdminService) assertKeyTenant(ctx context.Context, caller Caller, id string) (*atypes.APIKey, error) {
	k, err := s.apikeys.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if k == nil {
		return nil, apperrors.New(apperrors.ErrNotFound, "api key not found", nil)
	}
	if !caller.IsPlatformAdmin && k.TenantID != caller.TenantID {
		return nil, apperrors.New(apperrors.ErrForbidden, "api key belongs to another tenant", nil)
	}
	return k, nil
}

// SetKeyStatus 独立启用/禁用 key（active ⇄ disabled）。
func (s *AdminService) SetKeyStatus(ctx context.Context, caller Caller, id, status string) (*atypes.APIKey, error) {
	if _, err := s.assertKeyTenant(ctx, caller, id); err != nil {
		return nil, err
	}
	ok, cur, err := s.apikeys.SetStatus(ctx, id, status)
	if err != nil {
		return nil, apperrors.New(apperrors.ErrInvalidParam, err.Error(), err)
	}
	if !ok {
		return nil, apperrors.New(apperrors.ErrNotFound, "api key not found", nil)
	}
	_ = cur
	k, err := s.apikeys.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// RevokeAPIKey 吊销 key（终态）。
func (s *AdminService) RevokeAPIKey(ctx context.Context, caller Caller, id string) error {
	if _, err := s.assertKeyTenant(ctx, caller, id); err != nil {
		return err
	}
	ok, err := s.apikeys.Revoke(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return apperrors.New(apperrors.ErrNotFound, "api key not found", nil)
	}
	return nil
}

// DeleteAPIKey 永久删除一条已吊销的 key。
// 只允许删除 revoked 终态；活跃/禁用 key 须先走 RevokeAPIKey，避免误删在用凭据。
func (s *AdminService) DeleteAPIKey(ctx context.Context, caller Caller, id string) error {
	k, err := s.assertKeyTenant(ctx, caller, id)
	if err != nil {
		return err
	}
	if k.Status != "revoked" {
		return apperrors.New(apperrors.ErrInvalidParam,
			"only revoked api keys can be deleted; revoke it first", nil)
	}
	ok, err := s.apikeys.Delete(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return apperrors.New(apperrors.ErrNotFound, "api key not found", nil)
	}
	return nil
}

// ---- 租户 ----

func (s *AdminService) ListTenants(ctx context.Context) ([]*atypes.TenantView, error) {
	return s.tenants.List(ctx)
}

func (s *AdminService) CreateTenant(ctx context.Context, name, slug string) (*atypes.TenantView, error) {
	t, err := s.tenants.Create(ctx, name, slug)
	if errors.Is(err, repository.ErrSlugExists) {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "tenant slug already exists", nil)
	}
	return t, err
}

// ---- 权限目录 ----

func (s *AdminService) PermissionCatalog() []string {
	return atypes.AllPermissions
}

func validatePerms(perms []string) error {
	valid := make(map[string]bool, len(atypes.AllPermissions)+1)
	for _, p := range atypes.AllPermissions {
		valid[p] = true
	}
	for _, p := range perms {
		if p == "" {
			continue
		}
		if !valid[p] {
			return apperrors.New(apperrors.ErrInvalidParam, "unknown permission: "+p, nil)
		}
	}
	return nil
}
