// @vitest-environment node
import { describe, it, expect, vi, beforeEach } from 'vitest'

// 各 API 模块的路径契约：防止前端路径与后端路由漂移。
// 只断言 HTTP 方法与路径，不重复测试 client 的鉴权/解包逻辑。
const m = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  del: vi.fn(),
  getPage: vi.fn(),
  getRaw: vi.fn(),
  http: { post: vi.fn() }
}))

vi.mock('../../src/api/client', () => ({
  ...m,
  ApiError: class ApiError extends Error {},
  setOnUnauthorized: vi.fn(),
  setTokenProvider: vi.fn(),
  setRefreshHandler: vi.fn(),
  http: m.http,
  rawHttp: { get: vi.fn() }
}))

import { fetchAlertRules, saveAlertRule, deleteAlertRule, fetchAlertEvents, evaluateAlertsNow } from '../../src/api/modules/alerts'
import { listAuditLogs, getAuditLog, auditStats } from '../../src/api/modules/audit'
import { login, fetchMe, refresh, logout, changePassword } from '../../src/api/modules/auth'
import { fetchBudget, updateBudgetLimit } from '../../src/api/modules/budget'
import { listUsagePaged, summarizeCost, costTrend } from '../../src/api/modules/cost'
import { listModelsPaged, batchDeleteModels, createModel, updateModel, deleteModel, restoreModel, syncModels, listPrices, createPrice, getModelCapabilities } from '../../src/api/modules/models'
import { listProviders, createProvider, updateProvider, deleteProvider, toggleProvider, testProvider } from '../../src/api/modules/providers'
import { qualityHistory, listProfiles, refreshProfile, updateProfileWeights } from '../../src/api/modules/quality'
import { getDecision, submitCorrection, getCorrectionRates, listStrategies, updateStrategy, publishStrategy, getPrivacy, updatePrivacy } from '../../src/api/modules/routing'
import { listSandboxJobs, getSandboxJob } from '../../src/api/modules/sandbox'
import { fetchPublicConfig, fetchHealth, fetchReady } from '../../src/api/modules/system'

beforeEach(() => {
  ;[m.get, m.post, m.put, m.del, m.getPage, m.getRaw, m.http.post].forEach(fn => {
    fn.mockReset()
    fn.mockResolvedValue({ items: [], total: 0 })
  })
})

describe('alerts API 路径契约', () => {
  it('规则与事件端点', async () => {
    await fetchAlertRules()
    expect(m.get).toHaveBeenCalledWith('/alerts/rules')
    await saveAlertRule({ name: 'x' } as never)
    expect(m.post).toHaveBeenCalledWith('/alerts/rules', { name: 'x' })
    await deleteAlertRule('rule-1')
    expect(m.del).toHaveBeenCalledWith('/alerts/rules/rule-1')
    await fetchAlertEvents()
    expect(m.get).toHaveBeenCalledWith('/alerts/events', {})
    await evaluateAlertsNow()
    expect(m.post).toHaveBeenCalledWith('/alerts/evaluate', {})
  })
})

describe('audit / auth / budget API 路径契约', () => {
  it('审计只读端点', async () => {
    await listAuditLogs()
    expect(m.get).toHaveBeenCalledWith('/audit/logs', {})
    await getAuditLog('log-1')
    expect(m.get).toHaveBeenCalledWith('/audit/logs/log-1')
    await auditStats()
    expect(m.get).toHaveBeenCalledWith('/audit/stats')
  })

  it('认证端点', async () => {
    await login('a@b.c', 'pw')
    expect(m.post).toHaveBeenCalledWith('/auth/login', { email: 'a@b.c', password: 'pw' })
    await fetchMe()
    expect(m.get).toHaveBeenCalledWith('/auth/me')
    await refresh()
    expect(m.post).toHaveBeenCalledWith('/auth/refresh')
    await logout()
    expect(m.post).toHaveBeenCalledWith('/auth/logout')
    await changePassword('old', 'new')
    expect(m.post).toHaveBeenCalledWith('/auth/change-password', { current_password: 'old', new_password: 'new' })
  })

  it('预算端点', async () => {
    await fetchBudget()
    expect(m.get).toHaveBeenCalledWith('/budget', undefined)
    await updateBudgetLimit(100)
    expect(m.put).toHaveBeenCalledWith('/budget', { monthly_limit: 100 })
  })
})

describe('cost / models API 路径契约', () => {
  it('成本端点', async () => {
    await listUsagePaged()
    expect(m.getPage).toHaveBeenCalledWith('/usage', {})
    await summarizeCost()
    expect(m.get).toHaveBeenCalledWith('/costs', {})
    await costTrend('day')
    expect(m.get).toHaveBeenCalledWith('/costs/trend', { granularity: 'day' })
  })

  it('模型端点含 batch-delete 与价格/能力', async () => {
    await listModelsPaged()
    expect(m.getPage).toHaveBeenCalledWith('/models', undefined)
    await batchDeleteModels(['m1'])
    expect(m.post).toHaveBeenCalledWith('/models/batch-delete', { ids: ['m1'] })
    await createModel({ name: 'm' } as never)
    expect(m.post).toHaveBeenCalledWith('/models', { name: 'm' })
    await updateModel('m1', {} as never)
    expect(m.put).toHaveBeenCalledWith('/models/m1', {})
    await deleteModel('m1')
    expect(m.del).toHaveBeenCalledWith('/models/m1')
    await restoreModel('m1')
    expect(m.post).toHaveBeenCalledWith('/models/m1/restore')
    await syncModels('p1')
    expect(m.post).toHaveBeenCalledWith('/models/sync', { provider_id: 'p1' })
    await listPrices('m1')
    expect(m.get).toHaveBeenCalledWith('/models/m1/prices')
    await getModelCapabilities('m1')
    expect(m.get).toHaveBeenCalledWith('/models/m1/capabilities')
  })
})

describe('providers / quality API 路径契约', () => {
  it('Provider CRUD、toggle、test', async () => {
    await listProviders()
    expect(m.get).toHaveBeenCalledWith('/providers', undefined)
    await createProvider({ name: 'p' } as never)
    expect(m.post).toHaveBeenCalledWith('/providers', { name: 'p' })
    await updateProvider('p1', {} as never)
    expect(m.put).toHaveBeenCalledWith('/providers/p1', {})
    await deleteProvider('p1')
    expect(m.del).toHaveBeenCalledWith('/providers/p1')
    await toggleProvider('p1', true)
    expect(m.post).toHaveBeenCalledWith('/providers/p1/toggle', { enabled: true })
    await testProvider('p1')
    expect(m.post).toHaveBeenCalledWith('/providers/p1/test', undefined, { timeout: 60000 })
  })

  it('质量画像端点', async () => {
    await qualityHistory('m1')
    expect(m.get).toHaveBeenCalledWith('/quality/history', { model_id: 'm1' })
    await listProfiles()
    expect(m.get).toHaveBeenCalledWith('/quality/profiles', {})
    await refreshProfile({} as never)
    expect(m.post).toHaveBeenCalledWith('/quality/profiles/refresh', {})
    await updateProfileWeights({} as never)
    expect(m.put).toHaveBeenCalledWith('/quality/profiles/weights', {})
  })
})

describe('routing / sandbox / system API 路径契约', () => {
  it('路由决策与纠正端点', async () => {
    await getDecision('d1')
    expect(m.get).toHaveBeenCalledWith('/routing/decisions/d1')
    await submitCorrection('d1', {} as never)
    expect(m.post).toHaveBeenCalledWith('/routing/decisions/d1/correction', {})
    await getCorrectionRates()
    expect(m.get).toHaveBeenCalledWith('/routing/decisions/corrections', {})
    await listStrategies()
    expect(m.get).toHaveBeenCalledWith('/routing/strategies')
    await updateStrategy('s1', {} as never)
    expect(m.put).toHaveBeenCalledWith('/routing/strategies/s1', {})
    await publishStrategy('s1', 2)
    expect(m.post).toHaveBeenCalledWith('/routing/strategies/s1/publish', { version: 2 })
    await getPrivacy()
    expect(m.get).toHaveBeenCalledWith('/routing/privacy', undefined)
    await updatePrivacy({} as never)
    expect(m.put).toHaveBeenCalledWith('/routing/privacy', {})
  })

  it('沙箱与系统端点', async () => {
    await listSandboxJobs()
    expect(m.get).toHaveBeenCalledWith('/sandbox/jobs', {})
    await getSandboxJob('j1')
    expect(m.get).toHaveBeenCalledWith('/sandbox/jobs/j1')
    await fetchPublicConfig()
    expect(m.get).toHaveBeenCalledWith('/config/public')
    await fetchHealth()
    expect(m.getRaw).toHaveBeenCalledWith('/health')
    await fetchReady()
    expect(m.getRaw).toHaveBeenCalledWith('/ready')
  })
})
