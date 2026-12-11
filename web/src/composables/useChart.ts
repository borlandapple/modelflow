import { onBeforeUnmount, onMounted, shallowRef, type Ref } from 'vue'
import * as echarts from 'echarts'
import type { EChartsOption } from 'echarts'

// 轻量 ECharts 组合式封装：容器 ref + setOption，自动 resize/dispose。
export function useChart(el: Ref<HTMLElement | null>): {
  mount: (option: EChartsOption) => void
} {
  const chart = shallowRef<echarts.ECharts | null>(null)

  function resize(): void {
    chart.value?.resize()
  }

  onMounted(() => {
    window.addEventListener('resize', resize)
  })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', resize)
    chart.value?.dispose()
  })

  function mount(option: EChartsOption): void {
    if (!el.value) return
    if (!chart.value) {
      chart.value = echarts.init(el.value)
    }
    chart.value.setOption(option, true)
  }

  return { mount }
}
