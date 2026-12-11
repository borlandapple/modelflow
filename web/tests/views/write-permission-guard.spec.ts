import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

// 写按钮门控的静态契约：只读用户进入页面后不得看到必然 403 的写操作。
// 与后端 authzTable 的写权限要求一一对应；新增写按钮时请同步补断言。
const here = dirname(fileURLToPath(import.meta.url))
function source(rel: string): string {
  return readFileSync(resolve(here, '../../src/views', rel), 'utf-8')
}

describe('写按钮权限门控', () => {
  it.each([
    ['providers/ProviderListView.vue', 'provider:write', 'provider:delete'],
    ['models/ModelListView.vue', 'model:write', 'model:delete'],
    ['routing/StrategyView.vue', 'router:write', null],
    ['routing/PrivacyView.vue', 'router:write', null],
    ['routing/DecisionDetailView.vue', 'router:write', null],
    ['quality/ProfileView.vue', 'quality:write', null],
    ['cost/AlertsView.vue', 'alert:write', null],
    ['cost/BudgetView.vue', 'budget:write', null],
    ['prompt/PlaygroundView.vue', 'prompt:write', null],
    ['prompt/ToolsView.vue', 'prompt:write', null]
  ])('%s 声明 %s 权限', (file, writePerm, deletePerm) => {
    const src = source(file)
    expect(src).toContain(`useAuthStore`)
    expect(src).toContain(`auth.can('${writePerm}')`)
    if (deletePerm) expect(src).toContain(`auth.can('${deletePerm}')`)
    expect(src).toContain('v-if="canWrite"')
  })

  it('Provider 删除按钮使用 provider:delete 门控', () => {
    expect(source('providers/ProviderListView.vue')).toContain('v-if="canDelete"')
  })

  it('Model 批量删除与逐行删除使用 model:delete 门控', () => {
    const src = source('models/ModelListView.vue')
    expect(src).toContain('v-if="canDelete && selected.length"')
    expect(src).toContain('v-else-if="canDelete"')
  })

  it('价格抽屉只读可见，新增版本才需要写权限', () => {
    const src = source('models/ModelListView.vue')
    expect(src).toContain('<el-button size="small" @click="openPrices(row)">价格</el-button>')
    expect(src).toContain('v-if="canWrite" type="primary" size="small" @click="addPrice"')
  })

  it('只读语义的 render / validate 按钮不被 write 门控误伤', () => {
    const tools = source('prompt/ToolsView.vue')
    expect(tools).toContain('@click="runValidate"')
    expect(tools).toContain('@click="runRender"')
    // runCompress 会落库，必须门控
    expect(tools).toContain('v-if="canWrite"')
    expect(tools).toContain('@click="runCompress"')
  })
})
