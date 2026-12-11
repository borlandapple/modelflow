import { get, getPage, post, put, del } from '../client'
import type { Paged } from '../client'
import type { AdminModel, ModelCapabilities, ModelPayload, ModelPrice } from '@/types/api'

export interface ModelPage {
  tenantId?: string
  providerId?: string
  keyword?: string
  limit?: number
  offset?: number
  includeDeleted?: boolean
  deletedOnly?: boolean
}

function pageParams(p: ModelPage): Record<string, unknown> | undefined {
  const params: Record<string, unknown> = {}
  if (p.tenantId) params.tenant_id = p.tenantId
  if (p.providerId) params.provider_id = p.providerId
  if (p.keyword) params.name = p.keyword
  if (p.limit) params.limit = p.limit
  if (p.offset) params.offset = p.offset
  if (p.includeDeleted) params.include_deleted = true
  if (p.deletedOnly) params.deleted_only = true
  return Object.keys(params).length ? params : undefined
}

export function listModels(page: ModelPage | string = {}): Promise<AdminModel[]> {
  const p: ModelPage = typeof page === 'string' ? { tenantId: page } : page
  return getPage<AdminModel>('/models', pageParams(p)).then(r => r.items)
}

/** P2-3: one round-trip list + total, for paginated views. */
export function listModelsPaged(page: ModelPage | string = {}): Promise<Paged<AdminModel>> {
  const p: ModelPage = typeof page === 'string' ? { tenantId: page } : page
  return getPage<AdminModel>('/models', pageParams(p))
}

export interface BatchDeleteResult {
  deleted: number
  archived: number
  failed: { id: string; reason: string }[]
}

export function batchDeleteModels(ids: string[]): Promise<BatchDeleteResult> {
  return post<BatchDeleteResult>('/models/batch-delete', { ids })
}

export function createModel(payload: ModelPayload & { tenant_id?: string }): Promise<AdminModel> {
  return post<AdminModel>('/models', payload)
}

export function updateModel(
  id: string,
  payload: Partial<{
    display_name: string
    context_window: number
    capabilities: string[]
    status: string
    enabled: boolean
  }>
): Promise<AdminModel> {
  return put<AdminModel>(`/models/${id}`, payload)
}

export interface DeleteModelResult {
  id: string
  status: 'deleted' | 'archived'
  message?: string
}

export function deleteModel(id: string): Promise<DeleteModelResult> {
  return del<DeleteModelResult>(`/models/${id}`)
}

/** 恢复已归档模型（清空 deleted_at 并重新启用）。 */
export function restoreModel(id: string): Promise<{ id: string; status: string }> {
  return post<{ id: string; status: string }>(`/models/${id}/restore`)
}

export function syncModels(providerId: string): Promise<{ created: number; existed: number }> {
  return post<{ created: number; existed: number }>('/models/sync', { provider_id: providerId })
}

export function listPrices(modelId: string): Promise<ModelPrice[]> {
  return get<ModelPrice[]>(`/models/${modelId}/prices`)
}

export interface PricePayload {
  /** 录入单位；1m 时 input/output/cached 的 *_per_1k 数值按每 1M 报价解释。 */
  price_unit?: '1k' | '1m'
  input_price_per_1k?: number
  output_price_per_1k?: number
  cached_price_per_1k?: number | null
  input_price_per_1m?: number
  output_price_per_1m?: number
  cached_price_per_1m?: number | null
}

export function createPrice(modelId: string, payload: PricePayload): Promise<ModelPrice> {
  return post<ModelPrice>(`/models/${modelId}/prices`, payload)
}

/** 解析模型能力（注册表标签 → 结构化能力集，只读）。 */
export function getModelCapabilities(modelId: string): Promise<ModelCapabilities> {
  return get<ModelCapabilities>(`/models/${modelId}/capabilities`)
}
