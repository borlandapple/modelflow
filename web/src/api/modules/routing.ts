import { get, getPage, post, put } from '../client'
import type { Paged } from '../client'
import type {
  CorrectionRateSummary, CorrectionType, DecisionFeedback,
  PrivacySettings, RoutingDecision, RoutingStrategy
} from '@/types/api'

export interface DecisionFilter {
  request_record_id?: string
  request_id?: string
  model_id?: string
  complexity?: string
  from?: string
  to?: string
  limit?: number
  offset?: number
}

export function listDecisions(filter: DecisionFilter = {}): Promise<RoutingDecision[]> {
  return getPage<RoutingDecision>('/routing/decisions', filter as Record<string, unknown>).then(r => r.items)
}

/** P2-3: one round-trip list + total, for paginated views. */
export function listDecisionsPaged(filter: DecisionFilter = {}): Promise<Paged<RoutingDecision>> {
  return getPage<RoutingDecision>('/routing/decisions', filter as Record<string, unknown>)
}

export function getDecision(id: string): Promise<RoutingDecision> {
  return get<RoutingDecision>(`/routing/decisions/${id}`)
}

/** M1：上报路由纠正信号（切换模型 / 重提请求 / 改 Prompt / 人工复核）。 */
export function submitCorrection(
  decisionId: string,
  payload: {
    correction_type: CorrectionType
    original_model_id?: string
    corrected_model_id?: string
    complexity?: string
    source?: 'user' | 'admin' | 'quality' | 'application'
    note?: string
  }
): Promise<DecisionFeedback> {
  return post<DecisionFeedback>(`/routing/decisions/${decisionId}/correction`, payload)
}

/** M1：按复杂度分桶查询纠正率，作为误判监控与在线学习的负反馈信号。 */
export function getCorrectionRates(filter: { from?: string; to?: string } = {}): Promise<CorrectionRateSummary> {
  return get<CorrectionRateSummary>('/routing/decisions/corrections', filter as Record<string, unknown>)
}

export function listStrategies(): Promise<RoutingStrategy[]> {
  return get<RoutingStrategy[]>('/routing/strategies')
}

export function updateStrategy(
  id: string,
  payload: Partial<{
    enabled: boolean
    weights: { quality: number; cost: number; latency: number; reliability: number }
    expected_output_tokens: Record<string, number>
    quality_scores: Record<string, number>
    latency_cold_start_ms: number
    max_candidates: number
    note?: string
  }>
): Promise<RoutingStrategy> {
  // P1-5：PUT 生成 draft，需再调用 publishStrategy 生效。
  return put<RoutingStrategy>(`/routing/strategies/${id}`, payload)
}

export function listStrategyVersions(id: string): Promise<RoutingStrategy[]> {
  return get<RoutingStrategy[]>(`/routing/strategies/${id}/versions`)
}

export function publishStrategy(id: string, version?: number): Promise<RoutingStrategy> {
  // 省略 version 时发布最新 draft；指定历史版本号即回滚。
  return post<RoutingStrategy>(`/routing/strategies/${id}/publish`, version === undefined ? {} : { version })
}

/** P1-4：读取当前（或指定）租户的隐私设置。tenantId 省略时由认证主体决定。 */
export function getPrivacy(tenantId?: string): Promise<PrivacySettings> {
  return get<PrivacySettings>('/routing/privacy', tenantId ? { tenant_id: tenantId } : undefined)
}

/** P1-4：设置租户是否允许云端候选。 */
export function updatePrivacy(payload: { tenant_id: string; allow_cloud: boolean }): Promise<PrivacySettings> {
  return put<PrivacySettings>('/routing/privacy', payload)
}
