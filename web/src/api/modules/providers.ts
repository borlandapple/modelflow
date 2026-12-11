import { get, post, put, del } from '../client'
import type { HealthCheckResult, Provider } from '@/types/api'

export interface ProviderPayload {
  name: string
  provider_type: string
  base_url: string
  description?: string
  enabled?: boolean
  api_key?: string
  config?: Record<string, unknown>
}

export function listProviders(enabledOnly = false): Promise<Provider[]> {
  return get<Provider[]>('/providers', enabledOnly ? { enabled_only: 'true' } : undefined)
}

export function createProvider(payload: ProviderPayload): Promise<Provider> {
  return post<Provider>('/providers', payload)
}

export function updateProvider(id: string, payload: Partial<ProviderPayload>): Promise<Provider> {
  return put<Provider>(`/providers/${id}`, payload)
}

export function deleteProvider(id: string): Promise<{ id: string; status: string }> {
  return del<{ id: string; status: string }>(`/providers/${id}`)
}

export function toggleProvider(id: string, enabled: boolean): Promise<{ id: string; enabled: boolean }> {
  return post<{ id: string; enabled: boolean }>(`/providers/${id}/toggle`, { enabled })
}

export function testProvider(id: string): Promise<HealthCheckResult> {
  return post<HealthCheckResult>(`/providers/${id}/test`, undefined, { timeout: 60000 })
}

