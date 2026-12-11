<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ score: number | undefined | null; width?: number }>()

const color = computed(() => {
  const s = props.score ?? 0
  if (s >= 80) return '#67c23a'
  if (s >= 60) return '#409eff'
  if (s >= 40) return '#e6a23c'
  return '#f56c6c'
})
</script>

<template>
  <div v-if="score !== null && score !== undefined" class="score-bar" :style="{ width: (width || 100) + 'px' }">
    <div class="fill" :style="{ width: Math.max(2, Math.min(100, score)) + '%', background: color }" />
    <span class="num">{{ score.toFixed(1) }}</span>
  </div>
  <span v-else class="muted">-</span>
</template>

<style scoped>
.score-bar {
  position: relative;
  height: 16px;
  background: #f0f2f5;
  border-radius: 8px;
  overflow: hidden;
  display: inline-block;
}
.fill {
  height: 100%;
  border-radius: 8px;
  transition: width 0.3s;
}
.num {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 10px;
  color: #303133;
}
.muted {
  color: #c0c4cc;
}
</style>
