import { ref, type Ref } from 'vue'

export interface Pager {
  page: Ref<number>
  size: Ref<number>
  total: Ref<number>
  /** 过滤条件变化时调用：回到第 1 页并重载 */
  reload: () => void
  /** 当前页数据 + 总数一起取；fetch 负责填自己的列表 */
  load: () => Promise<void>
}

/**
 * 服务端分页组合器。fetch(limit, offset) 由页面实现，
 * 内部应并行取列表与 count 并写入自己的表格数据。
 */
export function usePager(fetch: (limit: number, offset: number) => Promise<unknown>): Pager {
  const page = ref(1)
  const size = ref(20)
  const total = ref(0)

  async function load(): Promise<void> {
    const n = (await fetch(size.value, (page.value - 1) * size.value)) as number
    if (typeof n === 'number') total.value = n
  }

  function reload(): void {
    page.value = 1
    void load()
  }

  return { page, size, total, reload, load }
}
