import { get, getPage } from '../client'
import type { Paged } from '../client'
import type { TrendBucket, UsageRecord, UsageSummary } from '@/types/api'

export interface UsageFilter {
  tenant_id?: string
  model_id?: string
  provider_id?: string
  start_time?: string
  end_time?: string
  limit?: number
  offset?: number
}

export function listUsage(filter: UsageFilter = {}): Promise<UsageRecord[]> {
  return getPage<UsageRecord>('/usage', filter as Record<string, unknown>).then(r => r.items)
}

/** P2-3: one round-trip list + total, for paginated views. */
export function listUsagePaged(filter: UsageFilter = {}): Promise<Paged<UsageRecord>> {
  return getPage<UsageRecord>('/usage', filter as Record<string, unknown>)
}

export function summarizeCost(filter: UsageFilter = {}): Promise<UsageSummary> {
  return get<UsageSummary>('/costs', filter as Record<string, unknown>)
}

export function costTrend(
  granularity: 'hour' | 'day',
  filter: UsageFilter = {}
): Promise<TrendBucket[]> {
  return get<TrendBucket[]>('/costs/trend', {
    granularity,
    ...(filter as Record<string, unknown>)
  })
}

