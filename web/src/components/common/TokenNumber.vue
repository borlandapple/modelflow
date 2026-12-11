<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ value: number | null | undefined }>()

const text = computed(() => {
  const v = props.value
  if (v === null || v === undefined) return '-'
  if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(2)}M`
  if (v >= 1_000) return `${(v / 1_000).toFixed(1)}k`
  return String(v)
})
</script>

<template>
  <span>{{ text }}</span>
</template>
