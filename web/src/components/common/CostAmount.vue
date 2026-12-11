<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ value: number | null | undefined; digits?: number }>()

const text = computed(() => {
  if (props.value === null || props.value === undefined) return '-'
  const d = props.digits ?? (props.value > 0 && props.value < 0.01 ? 6 : 4)
  return `$${props.value.toFixed(d)}`
})
</script>

<template>
  <span class="mf-mono">{{ text }}</span>
</template>
