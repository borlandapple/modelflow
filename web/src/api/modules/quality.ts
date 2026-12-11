import { get, getPage, post, put } from '../client'
import type { Paged } from '../client'
import type { ModelAggregate, QualityHistory, QualityProfile, QualityRecord } from '@/types/api'

export interface QualityFilter {
  request_id?: string
  model_id?: string
  passed?: boolean
  limit?: number
  offset?: number
}

export function listQualityResults(filter: QualityFilter = {}): Promise<QualityRecord[]> {
  return getPage<QualityRecord>('/quality/results', filter as Record<string, unknown>).then(r => r.items)
}

/** P2-3: one round-trip list + total, for paginated views. */
export function listQualityResultsPaged(filter: QualityFilter = {}): Promise<Paged<QualityRecord>> {
  return getPage<QualityRecord>('/quality/results', filter as Record<string, unknown>)
}

export function qualityHistory(modelId: string): Promise<QualityHistory> {
  return get<QualityHistory>('/quality/history', { model_id: modelId })
}

export function qualityStats(): Promise<ModelAggregate[]> {
  return get<ModelAggregate[]>('/quality/stats')
}

// ---- P1-3 质量画像 ----
export interface ProfileFilter {
  tenant_id?: string
  model_id?: string
  task_type?: string
  complexity?: string
  limit?: number
  offset?: number
}

export function listProfiles(filter: ProfileFilter = {}): Promise<QualityProfile[]> {
  return get<QualityProfile[]>('/quality/profiles', filter as Record<string, unknown>)
}

/** 主动重算画像（异步，走 Outbox）。 */
export function refreshProfile(payload: {
  tenant_id: string
  model_id?: string
  task_type?: string
  complexity?: string
}): Promise<QualityProfile> {
  return post<QualityProfile>('/quality/profiles/refresh', payload)
}

/** 调整画像维度权重（需 quality:write，F0-1）。 */
export function updateProfileWeights(payload: {
  tenant_id: string
  model_id: string
  task_type?: string
  complexity?: string
  dimension_weights: Record<string, number>
}): Promise<QualityProfile> {
  return put<QualityProfile>('/quality/profiles/weights', payload)
}
