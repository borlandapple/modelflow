import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import * as authApi from '@/api/modules/auth'
import { setTokenProvider, setRefreshHandler } from '@/api/client'
import type { UserView } from '@/types/api'

// 设计文档 §3.2 禁止 Access Token 落 localStorage；access token 内存为主 +
// sessionStorage 兜底（刷新不丢登录）。refresh token 由后端以 HttpOnly Cookie 下发
// （P0-4），前端既不存储也读不到，XSS 无法窃取。
const SS_ACCESS = 'mf_access_token'

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string>(sessionStorage.getItem(SS_ACCESS) || '')
  const user = ref<UserView | null>(null)
  const permissions = ref<string[]>([])
  const meLoaded = ref(false)
  let mePromise: Promise<void> | null = null

  setTokenProvider(() => token.value)

  const isAuthenticated = computed(() => token.value !== '')

  function can(permission: string): boolean {
    if (permissions.value.includes('*')) return true
    return permissions.value.includes(permission)
  }

  function persist(access: string): void {
    token.value = access
    sessionStorage.setItem(SS_ACCESS, access)
  }

  async function login(email: string, password: string): Promise<void> {
    const result = await authApi.login(email, password)
    // refresh token 在 HttpOnly Cookie 中，响应体不再返回；这里只存 access token。
    persist(result.access_token)
    user.value = result.user
    meLoaded.value = false
    mePromise = null
    await loadMe()
  }

  // doRefresh 通过 HttpOnly Cookie 静默换新 access token（refresh token 前端不可见）。
  // 单飞由 api/client.ts 的 refreshing 锁保证。
  async function doRefresh(): Promise<boolean> {
    try {
      const result = await authApi.refresh()
      persist(result.access_token)
      return true
    } catch {
      clear()
      return false
    }
  }

  async function loadMe(): Promise<void> {
    if (!token.value) return
    try {
      const me = await authApi.fetchMe()
      user.value = me.user
      permissions.value = me.permissions || []
      meLoaded.value = true
    } catch {
      meLoaded.value = false
      // 401 由拦截器处理
    }
  }

  // ensureMe 幂等加载当前身份（刷新后 sessionStorage 有 token 但权限为空时用）。
  // 单飞：并发导航只发一次 /auth/me。
  async function ensureMe(): Promise<void> {
    if (!token.value || meLoaded.value) return
    if (mePromise) return mePromise
    mePromise = loadMe().finally(() => { mePromise = null })
    return mePromise
  }

  function clear(): void {
    token.value = ''
    user.value = null
    permissions.value = []
    meLoaded.value = false
    mePromise = null
    sessionStorage.removeItem(SS_ACCESS)
  }

  async function logout(): Promise<void> {
    try {
      // 服务端吊销 refresh token 族并清除 HttpOnly Cookie。
      await authApi.logout()
    } catch {
      /* 服务端登出失败仍本地清理 */
    }
    clear()
  }

  // 注册给 axios 拦截器：401 时尝试静默续期
  setRefreshHandler(doRefresh)

  return { token, user, permissions, meLoaded, isAuthenticated, can, login, loadMe, ensureMe, logout, clear, doRefresh }
})
