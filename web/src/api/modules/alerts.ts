import { get, post, del } from '../client'
import type { AlertRule, AlertEvent } from '@/types/api'

export interface AlertEventFilter {
  tenant_id?: string
  rule_id?: string
  kind?: string
  limit?: number
  offset?: number
}

export function fetchAlertRules(): Promise<{ items: AlertRule[]; total: number }> {
  return get('/alerts/rules')
}

export function saveAlertRule(rule: Partial<AlertRule>): Promise<AlertRule> {
  return post('/alerts/rules', rule)
}

export function deleteAlertRule(id: string): Promise<{ deleted: string }> {
  return del(`/alerts/rules/${id}`)
}

export function fetchAlertEvents(filter: AlertEventFilter = {}): Promise<{ items: AlertEvent[]; total: number }> {
  return get('/alerts/events', filter as Record<string, unknown>)
}

export function evaluateAlertsNow(): Promise<{ fired: number }> {
  return post('/alerts/evaluate', {})
}
