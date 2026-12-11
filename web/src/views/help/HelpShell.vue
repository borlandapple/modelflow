<template>
  <div class="help-shell">
    <header class="help-hero">
      <div class="hero-deco deco-a"></div>
      <div class="hero-deco deco-b"></div>
      <div class="hero-main">
        <div class="hero-icon">
          <el-icon :size="26"><component :is="heroIcon" /></el-icon>
        </div>
        <div class="hero-text">
          <div class="hero-eyebrow">MODELFLOW AI · 使用文档</div>
          <h1>{{ title }}</h1>
          <p>{{ subtitle }}</p>
        </div>
      </div>
      <nav class="hero-nav" aria-label="帮助文档导航">
        <RouterLink
          v-for="p in pages"
          :key="p.path"
          :to="p.path"
          class="hero-nav-link"
          :class="{ active: route.path === p.path }"
        >
          <el-icon><component :is="iconMap[p.icon as keyof typeof iconMap]" /></el-icon>
          {{ p.title }}
        </RouterLink>
      </nav>
    </header>

    <div class="help-body">
      <aside class="help-aside">
        <el-input
          v-model="keyword"
          class="aside-search"
          placeholder="搜索本页章节…"
          clearable
          :prefix-icon="Search"
        />
        <div class="aside-caption">本页目录</div>
        <nav class="section-nav">
          <a
            v-for="s in filteredSections"
            :key="s.id"
            :href="`#${s.id}`"
            class="section-link"
            :class="{ active: activeId === s.id }"
            @click.prevent="go(s.id)"
          >
            <el-icon><component :is="iconMap[(s.icon || 'doc') as keyof typeof iconMap]" /></el-icon>
            <span>{{ s.title }}</span>
          </a>
          <div v-if="!filteredSections.length" class="aside-empty">没有匹配的章节</div>
        </nav>
        <div class="aside-hint">
          <el-icon><InfoFilled /></el-icon>
          <span>文档按当前版本实现编写。配置项以页面表单为准，排错以决策日志为准。</span>
        </div>
      </aside>

      <main ref="mainEl" class="help-main">
        <slot />
      </main>
    </div>

    <Transition name="help-fade">
      <button v-if="showTop" class="back-top" type="button" title="回到顶部" @click="toTop">
        <el-icon :size="18"><Top /></el-icon>
      </button>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import {
  Search,
  Top,
  Document,
  Reading,
  Connection,
  Setting,
  Grid,
  DataLine,
  Tools,
  WarningFilled,
  QuestionFilled,
  MagicStick,
  Monitor,
  Coin,
  User,
  Link,
  InfoFilled
} from '@element-plus/icons-vue'

const iconMap = {
  doc: Document,
  reading: Reading,
  connection: Connection,
  setting: Setting,
  grid: Grid,
  data: DataLine,
  tools: Tools,
  warning: WarningFilled,
  question: QuestionFilled,
  magic: MagicStick,
  monitor: Monitor,
  coin: Coin,
  user: User,
  link: Link,
  info: InfoFilled,
  search: Search
}

const props = withDefaults(
  defineProps<{
    title: string
    subtitle: string
    icon?: string
    sections: { id: string; title: string; icon?: string; keywords?: string }[]
  }>(),
  { icon: 'doc' }
)

const route = useRoute()
const keyword = ref('')
const activeId = ref(props.sections[0]?.id || '')
const showTop = ref(false)
const mainEl = ref<HTMLElement | null>(null)

const heroIcon = computed(() => iconMap[(props.icon || 'doc') as keyof typeof iconMap])

const pages = [
  { title: '功能总览', path: '/help', icon: 'reading' },
  { title: 'API 调用', path: '/help/api', icon: 'connection' },
  { title: '常见问题', path: '/help/troubleshooting', icon: 'question' }
]

const filteredSections = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return props.sections
  return props.sections.filter((s) => `${s.title} ${s.keywords || ''}`.toLowerCase().includes(q))
})

function go(id: string) {
  activeId.value = id
  document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function toTop() {
  const scroller = mainEl.value?.closest('.el-main') as HTMLElement | null
  if (scroller) scroller.scrollTo({ top: 0, behavior: 'smooth' })
  else mainEl.value?.scrollTo({ top: 0, behavior: 'smooth' })
}

let observer: IntersectionObserver | null = null

function onScroll(e: Event) {
  const t = e.target as HTMLElement | null
  if (t && typeof t.scrollTop === 'number') showTop.value = t.scrollTop > 400
}

onMounted(() => {
  window.addEventListener('scroll', onScroll, true)
  observer = new IntersectionObserver(
    (entries) => {
      const visible = entries
        .filter((e) => e.isIntersecting)
        .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
      if (visible[0]?.target.id) activeId.value = visible[0].target.id
    },
    { rootMargin: '-24px 0px -70% 0px', threshold: 0 }
  )
  mainEl.value?.querySelectorAll('section[id]').forEach((el) => observer?.observe(el))
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll, true)
  observer?.disconnect()
})
</script>

<style>
.help-shell {
  padding: 20px;
  color: #303133;
}

.help-hero {
  position: relative;
  overflow: hidden;
  border-radius: 14px;
  padding: 26px 30px 0;
  color: #fff;
  background: linear-gradient(120deg, #163f7a 0%, #1d65b8 52%, #2b8fd6 100%);
  box-shadow: 0 8px 24px rgba(29, 101, 184, 0.18);
}

.hero-deco {
  position: absolute;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.08);
  pointer-events: none;
}

.deco-a {
  width: 240px;
  height: 240px;
  right: -60px;
  top: -130px;
}

.deco-b {
  width: 150px;
  height: 150px;
  right: 150px;
  bottom: -110px;
}

.hero-main {
  position: relative;
  display: flex;
  align-items: center;
  gap: 18px;
}

.hero-icon {
  flex: 0 0 auto;
  width: 54px;
  height: 54px;
  border-radius: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(255, 255, 255, 0.16);
  border: 1px solid rgba(255, 255, 255, 0.25);
}

.hero-eyebrow {
  font-size: 11px;
  letter-spacing: 2px;
  opacity: 0.75;
  margin-bottom: 4px;
}

.hero-text h1 {
  margin: 0;
  font-size: 24px;
  font-weight: 600;
  line-height: 1.3;
}

.hero-text p {
  margin: 6px 0 0;
  font-size: 13px;
  opacity: 0.85;
}

.hero-nav {
  position: relative;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 22px;
}

.hero-nav-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 9px 16px;
  border-radius: 8px 8px 0 0;
  color: rgba(255, 255, 255, 0.78);
  text-decoration: none;
  font-size: 13px;
  transition: background 0.2s, color 0.2s;
}

.hero-nav-link:hover {
  background: rgba(255, 255, 255, 0.12);
  color: #fff;
}

.hero-nav-link.active {
  background: #fff;
  color: #1d65b8;
  font-weight: 600;
}

.help-body {
  display: grid;
  grid-template-columns: 216px minmax(0, 1fr);
  gap: 16px;
  margin-top: 16px;
  align-items: start;
}

.help-aside {
  position: sticky;
  top: 12px;
  padding: 14px;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 12px;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.03);
}

.aside-search {
  width: 100%;
}

.aside-caption {
  margin: 16px 4px 8px;
  font-size: 11px;
  letter-spacing: 1px;
  color: #909399;
}

.section-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: calc(100vh - 250px);
  overflow-y: auto;
}

.section-link {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 7px;
  color: #606266;
  font-size: 13px;
  text-decoration: none;
  border-left: 3px solid transparent;
  transition: background 0.15s, color 0.15s;
}

.section-link:hover {
  background: #f5f7fa;
  color: #1d65b8;
}

.section-link.active {
  background: #eaf3ff;
  color: #1d65b8;
  font-weight: 600;
  border-left-color: #1d65b8;
}

.aside-empty {
  padding: 16px 8px;
  font-size: 12px;
  color: #909399;
  text-align: center;
}

.aside-hint {
  display: flex;
  gap: 6px;
  margin-top: 14px;
  padding: 10px;
  border-radius: 8px;
  background: #f7f9fc;
  color: #909399;
  font-size: 11px;
  line-height: 1.6;
}

.aside-hint .el-icon {
  flex: 0 0 auto;
  margin-top: 2px;
  color: #409eff;
}

.help-main {
  min-width: 0;
  padding: 22px 26px 30px;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 12px;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.03);
}

.help-main section {
  scroll-margin-top: 16px;
  margin-bottom: 34px;
}

.help-main section:last-child {
  margin-bottom: 0;
}

.help-main h3 {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 16px;
  padding-bottom: 10px;
  border-bottom: 1px solid #ebeef5;
  font-size: 17px;
  font-weight: 600;
  color: #1f2d3d;
}

.help-main h3::before {
  content: '';
  width: 4px;
  height: 16px;
  border-radius: 2px;
  background: #1d65b8;
}

.help-main h4 {
  margin: 20px 0 10px;
  font-size: 14px;
  font-weight: 600;
  color: #303133;
}

.help-main p,
.help-main li {
  font-size: 13px;
  line-height: 1.75;
  color: #606266;
}

.help-main p {
  margin: 8px 0;
}

.help-main ul,
.help-main ol {
  padding-left: 20px;
  margin: 8px 0;
}

.help-main li {
  margin-bottom: 5px;
}

.help-main strong {
  color: #303133;
}

.help-main .el-table,
.help-main .el-collapse {
  border-radius: 8px;
  overflow: hidden;
}

.help-main .el-collapse-item__header {
  font-size: 13px;
  font-weight: 600;
  color: #303133;
}

.help-main .el-collapse-item__content {
  padding-bottom: 12px;
}

.help-grid {
  display: grid;
  gap: 12px;
}

.help-grid.cols-2 {
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
}

.help-grid.cols-3 {
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
}

.help-tip {
  margin-top: 12px;
}

.help-muted {
  color: #909399;
  font-size: 12px;
}

.help-mono {
  font-family: 'JetBrains Mono', Consolas, Monaco, monospace;
  font-size: 12px;
  background: #f4f6f9;
  border: 1px solid #e9edf2;
  border-radius: 4px;
  padding: 1px 5px;
  color: #1d65b8;
}

.back-top {
  position: fixed;
  right: 24px;
  bottom: 28px;
  z-index: 20;
  width: 38px;
  height: 38px;
  border: none;
  border-radius: 50%;
  background: #1d65b8;
  color: #fff;
  cursor: pointer;
  box-shadow: 0 4px 14px rgba(29, 101, 184, 0.35);
  display: flex;
  align-items: center;
  justify-content: center;
  transition: transform 0.2s, background 0.2s;
}

.back-top:hover {
  background: #174e91;
  transform: translateY(-2px);
}

.help-fade-enter-active,
.help-fade-leave-active {
  transition: opacity 0.2s;
}

.help-fade-enter-from,
.help-fade-leave-to {
  opacity: 0;
}

@media (max-width: 1100px) {
  .help-body {
    grid-template-columns: 1fr;
  }

  .help-aside {
    position: static;
  }

  .section-nav {
    flex-direction: row;
    flex-wrap: wrap;
    max-height: none;
  }
}
</style>
