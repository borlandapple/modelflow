<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter, RouterView } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import * as systemApi from '@/api/modules/system'

const systemUp = ref<boolean | null>(null)
onMounted(async () => {
  try {
    const h = await systemApi.fetchHealth()
    systemUp.value = h.status === 'ok'
  } catch {
    systemUp.value = false
  }
})

const route = useRoute()
const router = useRouter()
const app = useAppStore()
const auth = useAuthStore()

interface MenuItem {
  path: string
  title: string
  icon: string
  permission: string
}

interface MenuGroup {
  index: string
  title: string
  icon: string
  items: MenuItem[]
}

// 顶级项：首页与帮助文档不参与折叠分组
const homeMenu: MenuItem = { path: '/dashboard', title: 'Dashboard', icon: 'Odometer', permission: 'dashboard:read' }
const helpMenu: MenuItem = { path: '/help', title: '帮助文档', icon: 'QuestionFilled', permission: 'dashboard:read' }

// 功能相近的菜单合并为可折叠分组；分组图标沿用组内首项图标
const menuGroups: MenuGroup[] = [
  {
    index: 'grp-models', title: '模型与供应商', icon: 'Connection',
    items: [
      { path: '/providers', title: 'Provider 管理', icon: 'Connection', permission: 'provider:read' },
      { path: '/models', title: '模型管理', icon: 'Cpu', permission: 'model:read' },
      { path: '/models/capabilities', title: '模型能力', icon: 'Operation', permission: 'model:read' }
    ]
  },
  {
    index: 'grp-routing', title: '智能路由', icon: 'Guide',
    items: [
      { path: '/routing/strategies', title: '路由策略', icon: 'Guide', permission: 'router:read' },
      { path: '/decisions', title: '路由决策', icon: 'Promotion', permission: 'router:read' },
      { path: '/routing/privacy', title: '路由隐私', icon: 'Lock', permission: 'router:read' }
    ]
  },
  {
    index: 'grp-prompt', title: 'Prompt 工程', icon: 'MagicStick',
    items: [
      { path: '/prompt/rules', title: 'Prompt 优化', icon: 'MagicStick', permission: 'prompt:read' },
      { path: '/prompt/playground', title: '优化演练', icon: 'EditPen', permission: 'prompt:read' },
      { path: '/prompt/records', title: '优化记录', icon: 'Tickets', permission: 'prompt:read' },
      { path: '/prompt/tools', title: 'Prompt 工具箱', icon: 'Tools', permission: 'prompt:read' },
      { path: '/prompt/templates', title: 'Prompt 模板', icon: 'Files', permission: 'prompt:read' }
    ]
  },
  {
    index: 'grp-quality', title: '质量与验证', icon: 'CircleCheck',
    items: [
      { path: '/quality/results', title: '质量引擎', icon: 'CircleCheck', permission: 'quality:read' },
      { path: '/quality/models', title: '模型质量', icon: 'DataLine', permission: 'quality:read' },
      { path: '/quality/profiles', title: '质量画像', icon: 'TrendCharts', permission: 'quality:read' },
      { path: '/sandbox/jobs', title: '沙箱作业', icon: 'Monitor', permission: 'sandbox:read' }
    ]
  },
  {
    index: 'grp-cost', title: '成本与预算', icon: 'Wallet',
    items: [
      { path: '/usage', title: 'Usage 统计', icon: 'Histogram', permission: 'usage:read' },
      { path: '/cost', title: '成本中心', icon: 'Wallet', permission: 'cost:read' },
      { path: '/budget', title: '预算管理', icon: 'Coin', permission: 'budget:read' },
      { path: '/alerts', title: '告警中心', icon: 'Bell', permission: 'alert:read' }
    ]
  },
  {
    index: 'grp-system', title: '系统管理', icon: 'Setting',
    items: [
      { path: '/settings/users', title: '用户管理', icon: 'User', permission: 'system:user:read' },
      { path: '/settings/roles', title: '角色管理', icon: 'Lock', permission: 'system:role:read' },
      { path: '/settings/api-keys', title: 'API Key', icon: 'Key', permission: 'system:apikey:read' },
      { path: '/settings/audit-logs', title: '审计日志', icon: 'DocumentChecked', permission: 'audit:read' },
      { path: '/settings/system', title: '系统设置', icon: 'Setting', permission: 'dashboard:read' }
    ]
  }
]

// 权限未就绪（刷新瞬间）先全量显示，避免管理员菜单闪烁为空；
// 组内无可见项时整组隐藏，避免空分组占位。
const canSee = (m: MenuItem): boolean => auth.permissions.length === 0 || auth.can(m.permission)
const showHome = computed(() => canSee(homeMenu))
const showHelp = computed(() => canSee(helpMenu))
const groups = computed(() =>
  menuGroups
    .map((g) => ({ ...g, items: g.items.filter(canSee) }))
    .filter((g) => g.items.length > 0)
)

const activeMenu = computed(() => {
  if (route.path.startsWith('/decisions')) return '/decisions'
  if (route.path.startsWith('/routing/privacy')) return '/routing/privacy'
  if (route.path.startsWith('/routing')) return '/routing/strategies'
  if (route.path.startsWith('/models/capabilities')) return '/models/capabilities'
  if (route.path.startsWith('/prompt/playground')) return '/prompt/playground'
  if (route.path.startsWith('/prompt/records')) return '/prompt/records'
  if (route.path.startsWith('/prompt/tools')) return '/prompt/tools'
  if (route.path.startsWith('/prompt/templates')) return '/prompt/templates'
  if (route.path.startsWith('/prompt')) return '/prompt/rules'
  if (route.path.startsWith('/quality/models')) return '/quality/models'
  if (route.path.startsWith('/quality/profiles')) return '/quality/profiles'
  if (route.path.startsWith('/sandbox')) return '/sandbox/jobs'
  if (route.path.startsWith('/quality')) return '/quality/results'
  if (route.path.startsWith('/settings/roles')) return '/settings/roles'
  if (route.path.startsWith('/settings/api-keys')) return '/settings/api-keys'
  if (route.path.startsWith('/settings/audit-logs')) return '/settings/audit-logs'
  if (route.path.startsWith('/settings')) return '/settings/users'
  if (route.path.startsWith('/help')) return '/help'
  return route.path
})

// 进入某个分组内的页面时自动展开该分组，避免刷新后看不到当前菜单位置
const menuRef = ref<{ open: (index: string) => void } | null>(null)
watch(activeMenu, (path) => {
  void nextTick(() => {
    const group = menuGroups.find((g) => g.items.some((m) => m.path === path))
    if (group) menuRef.value?.open(group.index)
  })
}, { immediate: true })

function onCommand(cmd: string): void {
  if (cmd === 'logout') {
    void auth.logout()
    router.push({ name: 'Login' })
  } else if (cmd === 'profile') {
    router.push({ name: 'Profile' })
  }
}
</script>

<template>
  <el-container style="height: 100%">
    <el-aside
      :width="app.sidebarCollapsed ? '64px' : '220px'"
      :class="['app-sidebar', { 'is-collapsed': app.sidebarCollapsed }]"
      style="transition: width 0.2s ease-in-out"
    >
      <el-menu
        ref="menuRef"
        :default-active="activeMenu"
        :collapse="app.sidebarCollapsed"
        router
        background-color="#001529"
        text-color="#a6adb4"
        active-text-color="#ffffff"
        style="min-height: 100%"
      >
        <div class="brand">
          <span class="brand-full">ModelFlow AI</span>
          <span class="brand-mini">MF</span>
        </div>
        <el-menu-item v-if="showHome" :index="homeMenu.path">
          <el-icon><component :is="homeMenu.icon" /></el-icon>
          <template #title>{{ homeMenu.title }}</template>
        </el-menu-item>
        <el-sub-menu v-for="g in groups" :key="g.index" :index="g.index">
          <template #title>
            <el-icon><component :is="g.icon" /></el-icon>
            <span>{{ g.title }}</span>
          </template>
          <el-menu-item v-for="m in g.items" :key="m.path" :index="m.path">
            <el-icon><component :is="m.icon" /></el-icon>
            <template #title>{{ m.title }}</template>
          </el-menu-item>
        </el-sub-menu>
        <el-menu-item v-if="showHelp" :index="helpMenu.path">
          <el-icon><component :is="helpMenu.icon" /></el-icon>
          <template #title>{{ helpMenu.title }}</template>
        </el-menu-item>
      </el-menu>
    </el-aside>

    <el-container>
      <el-header class="topbar">
        <div class="left">
          <el-button text @click="app.toggleSidebar()">
            <el-icon size="18"><Fold v-if="!app.sidebarCollapsed" /><Expand v-else /></el-icon>
          </el-button>
          <span class="page-title">{{ (route.meta.title as string) || '' }}</span>
        </div>
        <div class="right">
          <el-tooltip v-if="systemUp !== null" :content="systemUp ? '后端服务正常' : '后端服务不可达'" placement="bottom">
            <span class="sys-dot" :class="systemUp ? 'up' : 'down'" />
          </el-tooltip>
          <el-dropdown @command="onCommand">
            <span class="user-chip">
              <el-icon><UserFilled /></el-icon>
              {{ auth.user?.email || '未登录' }}
              <el-tag v-if="auth.user" size="small" type="info">{{ auth.user.role }}</el-tag>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="profile">个人档案</el-dropdown-item>
                <el-dropdown-item command="logout" divided>退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>
      <el-main style="padding: 0; overflow-y: auto">
        <router-view v-slot="{ Component }">
          <transition name="fade" mode="out-in">
            <component :is="Component" />
          </transition>
        </router-view>
      </el-main>
    </el-container>
  </el-container>
</template>

<style scoped>
/* 菜单项超出视口高度时，溢出部分仍在侧边栏内滚动并保持同一深色背景，
   不能让 el-menu 固定 height:100% 后把后半段菜单铺在 el-aside 的白底上。 */
.app-sidebar {
  background-color: #001529;
  overflow-y: auto;
  overflow-x: hidden;
}
:deep(.el-menu) {
  border-right: none;
}

/* 折叠动画：Element Plus 默认把 title 的 span 直接 width:0 / visibility:hidden，
   是瞬间生效的，而侧栏宽度有 0.2s 过渡，导致文字"最后突然消失"。
   这里改成 max-width + opacity 过渡，与侧栏宽度同步平滑收拢。 */
:deep(.el-menu-item > span),
:deep(.el-sub-menu__title > span) {
  display: inline-block;
  vertical-align: middle;
  white-space: nowrap;
  overflow: hidden;
  max-width: 200px;
  opacity: 1;
  transition: max-width 0.2s ease-in-out, opacity 0.2s ease-in-out;
}
:deep(.el-menu--collapse > .el-menu-item > span),
:deep(.el-menu--collapse > .el-sub-menu > .el-sub-menu__title > span),
:deep(.el-menu--collapse > .el-menu-item-group > ul > .el-sub-menu > .el-sub-menu__title > span) {
  width: auto !important;
  height: auto !important;
  visibility: visible !important;
  max-width: 0;
  opacity: 0;
}

.brand {
  height: 48px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-weight: 600;
  letter-spacing: 1px;
  background: #001122;
  white-space: nowrap;
}
.brand-full,
.brand-mini {
  display: inline-block;
  vertical-align: middle;
  overflow: hidden;
  transition: max-width 0.2s ease-in-out, opacity 0.2s ease-in-out;
}
.brand-full { max-width: 200px; opacity: 1; }
.brand-mini { max-width: 0; opacity: 0; }
.app-sidebar.is-collapsed .brand-full { max-width: 0; opacity: 0; }
.app-sidebar.is-collapsed .brand-mini { max-width: 40px; opacity: 1; }
.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: #fff;
  border-bottom: 1px solid #e4e7ed;
  height: 52px;
}
.topbar .left {
  display: flex;
  align-items: center;
  gap: 8px;
}
.page-title {
  font-weight: 600;
  color: #303133;
}
.user-chip {
  display: flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  color: #606266;
}
.right {
  display: flex;
  align-items: center;
  gap: 14px;
}
.sys-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  display: inline-block;
}
.sys-dot.up {
  background: #67c23a;
  box-shadow: 0 0 4px #67c23a;
}
.sys-dot.down {
  background: #f56c6c;
  box-shadow: 0 0 4px #f56c6c;
}
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.15s;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
