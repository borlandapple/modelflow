import { get, getRaw } from '../client'
import type { HealthResult, PublicConfig } from '@/types/api'

export function fetchPublicConfig(): Promise<PublicConfig> {
  // /api/v1/config/public 返回裸 JSON（无 envelope），get() 透传
  return get<PublicConfig>('/config/public')
}

export function fetchHealth(): Promise<HealthResult> {
  return getRaw<HealthResult>('/health')
}

export function fetchReady(): Promise<HealthResult> {
  return getRaw<HealthResult>('/ready')
}
