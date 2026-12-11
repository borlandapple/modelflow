<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ status: string }>()

// health_status / 通用状态 → 语义色
const map: Record<string, { type: 'success' | 'danger' | 'warning' | 'info'; label: string }> = {
  healthy: { type: 'success', label: '健康' },
  unhealthy: { type: 'danger', label: '不健康' },
  degraded: { type: 'warning', label: '降级' },
  unknown: { type: 'info', label: '未知' },
  active: { type: 'success', label: '启用' },
  disabled: { type: 'info', label: '禁用' },
  deprecated: { type: 'warning', label: '已弃用' },
  succeeded: { type: 'success', label: '成功' },
  failed: { type: 'danger', label: '失败' },
  rolled_back: { type: 'warning', label: '已回滚' },
  skipped: { type: 'info', label: '跳过' }
}

const entry = computed(() => map[props.status] || { type: 'info' as const, label: props.status || '-' })
</script>

<template>
  <el-tag :type="entry.type" size="small" effect="light">{{ entry.label }}</el-tag>
</template>
