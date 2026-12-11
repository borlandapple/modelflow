import axios, { AxiosError, type AxiosInstance, type AxiosRequestConfig } from 'axios'
import { ElMessage } from 'element-plus'

export class ApiError extends Error {
  code: string
  constructor(code: string, message: string) {
    super(message)
    this.code = code
  }
}

// 401 回调由 main.ts 注册（避免 client→router 循环依赖）。
let onUnauthorized: () => void = () => {}
export function setOnUnauthorized(cb: () => void): void {
  onUnauthorized = cb
}

// token 注入回调（auth store 注册，避免 client→store 循环依赖）。
let tokenProvider: () => string = () => ''
export function setTokenProvider(fn: () => string): void {
  tokenProvider = fn
}

// 静默续期回调（auth store 注册）：返回 true 表示已换新 access token，可重试原请求。
let refreshHandler: () => Promise<boolean> = async () => false
export function setRefreshHandler(fn: () => Promise<boolean>): void {
  refreshHandler = fn
}

// 单飞锁：并发 401 只触发一次刷新。
let refreshing: Promise<boolean> | null = null

const base = import.meta.env.VITE_API_BASE_URL || '/api/v1'

export const http: AxiosInstance = axios.create({
  baseURL: base,
  timeout: 15000,
  // refresh token 走 HttpOnly Cookie，跨域部署必须携带凭证（P0-4）。
  // 同源部署（VITE_API_BASE_URL='/api/v1'）同样受益，无副作用。
  withCredentials: true
})

http.interceptors.request.use((config) => {
  const token = tokenProvider()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

interface Envelope {
  code?: string
  message?: string
  data?: unknown
}

http.interceptors.response.use(
  (resp) => {
    const body = resp.data as Envelope
    // /health、/ready、/config/public 等裸 JSON：无 code 字段直接透传
    if (body && typeof body === 'object' && typeof body.code === 'string') {
      if (body.code === 'OK') {
        resp.data = body.data
        return resp
      }
      const msg = body.message || '请求失败'
      ElMessage.error(`[${body.code}] ${msg}`)
      return Promise.reject(new ApiError(body.code, msg))
    }
    return resp
  },
  async (err: AxiosError<Envelope>) => {
    const status = err.response?.status
    const body = err.response?.data
    const url = err.config?.url || ''
    const isAuthEndpoint = url.includes('/auth/login') || url.includes('/auth/refresh')

    if (status === 401 && !isAuthEndpoint) {
      // 尝试一次静默续期并重放原请求（单飞）
      refreshing = refreshing ?? refreshHandler()
      const ok = await refreshing
      refreshing = null
      // 续期成功后重放：request 拦截器会自动注入刷新后的 access token
      if (ok && err.config) {
        return http.request(err.config)
      }
      onUnauthorized()
      ElMessage.error(body?.message || '登录已过期，请重新登录')
      return Promise.reject(new ApiError(body?.code || 'UNAUTHORIZED', 'unauthorized'))
    }

    const code = body?.code || err.code || 'NETWORK_ERROR'
    const message = body?.message || err.message || '网络错误'
    // 所有请求（含 /config/public 裸 JSON 端点）失败时统一提示，避免设置页空白无提示。
    // 错误同时以 ApiError reject，调用方可 catch 感知。
    ElMessage.error(`[${code}] ${message}`)
    return Promise.reject(new ApiError(code, message))
  }
)

export async function get<T>(url: string, params?: Record<string, unknown>, config?: AxiosRequestConfig): Promise<T> {
  const resp = await http.get<T>(url, { params, ...config })
  return resp.data
}

/** P2-3: paginated list response — client unwraps `data` to `{ items, total }`. */
export interface Paged<T> {
  items: T[]
  total: number
}

export async function getPage<T>(
  url: string,
  params?: Record<string, unknown>,
  config?: AxiosRequestConfig
): Promise<Paged<T>> {
  const data = await get<Paged<T>>(url, params, config)
  return {
    items: Array.isArray(data?.items) ? data.items : [],
    total: typeof data?.total === 'number' ? data.total : 0
  }
}

export async function post<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
  const resp = await http.post<T>(url, data, config)
  return resp.data
}

export async function put<T>(url: string, data?: unknown): Promise<T> {
  const resp = await http.put<T>(url, data)
  return resp.data
}

export async function del<T>(url: string): Promise<T> {
  const resp = await http.delete<T>(url)
  return resp.data
}

// 裸 JSON 端点（网关 /health /ready 不在 /api/v1 前缀下）。
export const rawHttp: AxiosInstance = axios.create({ timeout: 8000 })

export async function getRaw<T>(url: string): Promise<T> {
  const resp = await rawHttp.get<T>(url)
  return resp.data
}
