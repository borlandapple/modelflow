import { post, get } from '../client'
import type { LoginResult, MeResult } from '@/types/api'

export function login(email: string, password: string): Promise<LoginResult> {
  return post<LoginResult>('/auth/login', { email, password })
}

export function fetchMe(): Promise<MeResult> {
  return get<MeResult>('/auth/me')
}

// refresh token 由浏览器通过 HttpOnly Cookie 自动携带（P0-4），
// 前端不读取也不发送 token 明文；withCredentials 由 api/client.ts 统一开启。
export function refresh(): Promise<LoginResult> {
  return post<LoginResult>('/auth/refresh')
}

export function logout(): Promise<void> {
  return post<void>('/auth/logout')
}

export function changePassword(currentPassword: string, newPassword: string): Promise<void> {
  return post<void>('/auth/change-password', {
    current_password: currentPassword,
    new_password: newPassword
  })
}
