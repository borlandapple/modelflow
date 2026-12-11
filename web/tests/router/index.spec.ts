// @vitest-environment jsdom
import { describe, it, expect, vi } from 'vitest'

// MainLayout 及其依赖的 Element Plus 与路由守卫无关，用空壳替换避免加载。
vi.mock('../../src/layouts/MainLayout.vue', () => ({
  default: { name: 'MainLayout', template: '<div><slot /></div>' }
}))

vi.mock('../../src/stores/auth', () => ({
  useAuthStore: () => ({
    isAuthenticated: false,
    can: () => false,
    ensureMe: async () => {}
  })
}))

import router from '../../src/router'

function findRecord(name: string) {
  const found = router.getRoutes().find((r) => r.name === name)
  if (!found) throw new Error(`路由 ${name} 不存在`)
  return found
}

describe('路由权限码映射', () => {
  it.each([
    ['SandboxJobs', 'sandbox:read'],
    ['QualityResults', 'quality:read'],
    ['Alerts', 'alert:read'],
    ['PromptTemplates', 'prompt:read'],
    ['ProviderList', 'provider:read']
  ])('%s 要求 %s', (name, permission) => {
    expect(findRecord(name).meta.permission).toBe(permission)
  })

  it('沙箱作业不再误用 quality:read', () => {
    expect(findRecord('SandboxJobs').meta.permission).not.toBe('quality:read')
  })

  it('公开路由标记 public', () => {
    expect(findRecord('Login').meta.public).toBe(true)
    expect(findRecord('Forbidden').meta.public).toBe(true)
  })
})
