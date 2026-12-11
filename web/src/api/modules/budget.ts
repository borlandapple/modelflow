import { get, put } from '../client'
import type { BudgetAccount } from '@/types/api'

export function fetchBudget(tenantId?: string): Promise<BudgetAccount> {
  return get<BudgetAccount>('/budget', tenantId ? { tenant_id: tenantId } : undefined)
}

export function updateBudgetLimit(monthlyLimit: number): Promise<BudgetAccount> {
  return put<BudgetAccount>('/budget', { monthly_limit: monthlyLimit })
}
