import { onMounted, ref } from 'vue'
import { listModels } from '@/api/modules/models'
import type { AdminModel } from '@/types/api'

// 模块级共享缓存：一次加载全量模型（含归档），供多个页面复用。
// 历史质量记录可能引用已归档模型，所以必须 includeDeleted。
const registry = ref<AdminModel[]>([])
let loaded = false
let inflight: Promise<void> | null = null

function load(force = false): Promise<void> {
  if (loaded && !force) return Promise.resolve()
  if (inflight) return inflight
  inflight = listModels({ includeDeleted: true })
    .then((items) => {
      registry.value = items
      loaded = true
    })
    .catch(() => {
      // 映射失败时退回短 UUID 显示，不影响页面主流程。
    })
    .finally(() => {
      inflight = null
    })
  return inflight
}

export function useModelNames() {
  onMounted(() => {
    void load()
  })
  return {
    models: registry,
    reloadNames: () => load(true)
  }
}

export function findModel(id?: string): AdminModel | undefined {
  return id ? registry.value.find((m) => m.id === id) : undefined
}

export function shortModelId(id?: string): string {
  if (!id) return '-'
  return id.length <= 8 ? id : `${id.slice(0, 8)}…`
}

/** 名称 + 外部模型 ID；未命中映射时退回短 UUID。 */
export function modelLabel(id?: string): string {
  const m = findModel(id)
  if (!m) return shortModelId(id)
  return `${m.display_name} · ${m.external_model_id}`
}
