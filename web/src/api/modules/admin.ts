import { get, post, put, del } from '../client'

export interface AdminUser {
  id: string
  tenant_id: string
  email: string
  full_name: string
  role: string
  role_id: string
  status: string
}

export interface Role {
  id: string
  tenant_id: string
  name: string
  description: string
  is_builtin: boolean
  permissions: string[]
}

export interface ApiKeyRecord {
  id: string
  tenant_id: string
  user_id: string
  owner_email: string
  owner_name: string
  name: string
  key_prefix: string
  permissions: string[]
  status: string
  expires_at?: string
  last_used_at?: string
  created_at: string
}

export interface Tenant {
  id: string
  name: string
  slug: string
  status: string
}

// ---- 用户 ----
export const listUsers = (): Promise<AdminUser[]> => get<AdminUser[]>('/users')
export const getUser = (id: string): Promise<AdminUser> => get<AdminUser>(`/users/${id}`)
export const createUser = (payload: {
  email: string
  full_name: string
  role_id: string
  password: string
  tenant_id?: string
}): Promise<AdminUser> => post<AdminUser>('/users', payload)
export const deleteUser = (id: string): Promise<void> => del<void>(`/users/${id}`)
export const updateUser = (
  id: string,
  payload: Partial<{ full_name: string; status: string }>
): Promise<AdminUser> => put<AdminUser>(`/users/${id}`, payload)
export const assignRole = (id: string, roleId: string): Promise<AdminUser> =>
  post<AdminUser>(`/users/${id}/role`, { role_id: roleId })
export const setUserStatus = (id: string, status: string): Promise<AdminUser> =>
  post<AdminUser>(`/users/${id}/status`, { status })
export const resetPassword = (id: string, newPassword: string): Promise<void> =>
  post<void>(`/users/${id}/reset-password`, { new_password: newPassword })

// ---- 角色 ----
export const listRoles = (): Promise<Role[]> => get<Role[]>('/roles')
export const createRole = (payload: {
  name: string
  description: string
  permissions: string[]
}): Promise<Role> => post<Role>('/roles', payload)
export const updateRole = (
  id: string,
  payload: { description?: string; permissions?: string[] }
): Promise<Role> => put<Role>(`/roles/${id}`, payload)
export const deleteRole = (id: string): Promise<void> => del<void>(`/roles/${id}`)

// ---- 权限目录 ----
export const listPermissions = (): Promise<string[]> => get<string[]>('/permissions')

// ---- API Key（治理模型：归属 owner 用户，权限实时继承 owner 角色）----
export const listApiKeys = (): Promise<ApiKeyRecord[]> => get<ApiKeyRecord[]>('/api-keys')
export const createApiKey = (payload: {
  name: string
  owner_user_id?: string
}): Promise<{ api_key: string; record: ApiKeyRecord }> => post('/api-keys', payload)
export const setApiKeyStatus = (id: string, status: 'active' | 'disabled'): Promise<ApiKeyRecord> =>
  post<ApiKeyRecord>(`/api-keys/${id}/status`, { status })
export const revokeApiKey = (id: string): Promise<void> => del<void>(`/api-keys/${id}`)
// 永久删除仅适用于已吊销的 key；未吊销调用会返回 400。
export const deleteApiKey = (id: string): Promise<void> => del<void>(`/api-keys/${id}/permanent`)

// ---- 租户 ----
export const listTenants = (): Promise<Tenant[]> => get<Tenant[]>('/tenants')
export const createTenant = (payload: { name: string; slug: string }): Promise<Tenant> =>
  post<Tenant>('/tenants', payload)
