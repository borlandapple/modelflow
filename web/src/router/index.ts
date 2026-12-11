import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import MainLayout from '@/layouts/MainLayout.vue'

const routes: RouteRecordRaw[] = [
  { path: '/login', name: 'Login', component: () => import('@/views/LoginView.vue'), meta: { public: true } },
  {
    path: '/',
    component: MainLayout,
    children: [
      { path: '', redirect: '/dashboard' },
      { path: 'dashboard', name: 'Dashboard', component: () => import('@/views/DashboardView.vue'), meta: { title: 'Dashboard', permission: 'dashboard:read' } },
      { path: 'providers', name: 'ProviderList', component: () => import('@/views/providers/ProviderListView.vue'), meta: { title: 'Provider 管理', permission: 'provider:read' } },
      { path: 'models', name: 'ModelList', component: () => import('@/views/models/ModelListView.vue'), meta: { title: '模型管理', permission: 'model:read' } },
      { path: 'routing/strategies', name: 'RoutingStrategy', component: () => import('@/views/routing/StrategyView.vue'), meta: { title: '路由策略', permission: 'router:read' } },
      { path: 'routing/privacy', name: 'RoutingPrivacy', component: () => import('@/views/routing/PrivacyView.vue'), meta: { title: '路由隐私', permission: 'router:read' } },
      { path: 'decisions', name: 'DecisionList', component: () => import('@/views/routing/DecisionListView.vue'), meta: { title: '路由决策', permission: 'router:read' } },
      { path: 'decisions/:id', name: 'DecisionDetail', component: () => import('@/views/routing/DecisionDetailView.vue'), meta: { title: '决策详情', hidden: true, permission: 'router:read' } },
      { path: 'prompt/rules', name: 'PromptRules', component: () => import('@/views/prompt/RulesView.vue'), meta: { title: 'Prompt 规则', permission: 'prompt:read' } },
      { path: 'prompt/playground', name: 'PromptPlayground', component: () => import('@/views/prompt/PlaygroundView.vue'), meta: { title: '优化演练', permission: 'prompt:read' } },
      { path: 'prompt/records', name: 'PromptRecords', component: () => import('@/views/prompt/RecordsView.vue'), meta: { title: '优化记录', permission: 'prompt:read' } },
      { path: 'prompt/tools', name: 'PromptTools', component: () => import('@/views/prompt/ToolsView.vue'), meta: { title: 'Prompt 工具箱', permission: 'prompt:read' } },
      { path: 'prompt/templates', name: 'PromptTemplates', component: () => import('@/views/prompt/TemplatesView.vue'), meta: { title: 'Prompt 模板', permission: 'prompt:read' } },
      { path: 'quality/results', name: 'QualityResults', component: () => import('@/views/quality/ResultListView.vue'), meta: { title: '质量记录', permission: 'quality:read' } },
      { path: 'quality/models', name: 'QualityModels', component: () => import('@/views/quality/ModelHistoryView.vue'), meta: { title: '模型质量', permission: 'quality:read' } },
      { path: 'quality/profiles', name: 'QualityProfiles', component: () => import('@/views/quality/ProfileView.vue'), meta: { title: '质量画像', permission: 'quality:read' } },
      { path: 'sandbox/jobs', name: 'SandboxJobs', component: () => import('@/views/sandbox/JobsView.vue'), meta: { title: '沙箱作业', permission: 'sandbox:read' } },
      { path: 'models/capabilities', name: 'ModelCapabilities', component: () => import('@/views/models/CapabilitiesView.vue'), meta: { title: '模型能力', permission: 'model:read' } },
      { path: 'usage', name: 'Usage', component: () => import('@/views/cost/UsageView.vue'), meta: { title: 'Usage 统计', permission: 'usage:read' } },
      { path: 'cost', name: 'Cost', component: () => import('@/views/cost/CostView.vue'), meta: { title: '成本中心', permission: 'cost:read' } },
      { path: 'budget', name: 'Budget', component: () => import('@/views/cost/BudgetView.vue'), meta: { title: '预算管理', permission: 'budget:read' } },
      { path: 'alerts', name: 'Alerts', component: () => import('@/views/cost/AlertsView.vue'), meta: { title: '告警中心', permission: 'alert:read' } },
      { path: 'settings/users', name: 'SystemUsers', component: () => import('@/views/settings/UsersView.vue'), meta: { title: '用户管理', permission: 'system:user:read' } },
      { path: 'settings/roles', name: 'SystemRoles', component: () => import('@/views/settings/RolesView.vue'), meta: { title: '角色管理', permission: 'system:role:read' } },
      { path: 'settings/api-keys', name: 'SystemApiKeys', component: () => import('@/views/settings/ApiKeysView.vue'), meta: { title: 'API Key', permission: 'system:apikey:read' } },
      { path: 'settings/audit-logs', name: 'AuditLogs', component: () => import('@/views/settings/AuditLogsView.vue'), meta: { title: '审计日志', permission: 'audit:read' } },
      { path: 'settings/system', name: 'SystemConfig', component: () => import('@/views/settings/SystemView.vue'), meta: { title: '系统设置', permission: 'dashboard:read' } },
      { path: 'profile', name: 'Profile', component: () => import('@/views/settings/ProfileView.vue'), meta: { title: '个人档案' } },
      // 帮助文档
      { path: 'help', name: 'HelpIndex', component: () => import('@/views/help/HelpIndex.vue'), meta: { title: '帮助文档 - 快速开始' } },
      { path: 'help/api', name: 'HelpApi', component: () => import('@/views/help/HelpApi.vue'), meta: { title: '帮助文档 - API 调用' } },
      { path: 'help/troubleshooting', name: 'HelpTroubleshooting', component: () => import('@/views/help/HelpTroubleshooting.vue'), meta: { title: '帮助文档 - 常见问题' } }
    ]
  },
  { path: '/403', name: 'Forbidden', component: () => import('@/views/StatusView.vue'), props: { code: 403, text: '没有访问权限' }, meta: { public: true } },
  { path: '/:pathMatch(.*)*', name: 'NotFound', component: () => import('@/views/StatusView.vue'), props: { code: 404, text: '页面不存在' }, meta: { public: true } }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (to.meta.public) {
    if (auth.isAuthenticated && to.name === 'Login') return { name: 'Dashboard' }
    return true
  }
  if (!auth.isAuthenticated) {
    return { name: 'Login', query: { redirect: to.fullPath } }
  }
  // 刷新后 sessionStorage 有 token 但权限未加载：先幂等拉取 /auth/me 再判权限，
  // 否则会因权限为空误跳 403。
  await auth.ensureMe()
  if (!auth.isAuthenticated) {
    return { name: 'Login', query: { redirect: to.fullPath } }
  }
  const perm = to.meta.permission as string | undefined
  if (perm && !auth.can(perm)) {
    return { name: 'Forbidden' }
  }
  return true
})

export default router
