<script setup lang="ts">
import { computed } from 'vue'
import { findModel, shortModelId } from '@/composables/useModelNames'

const props = withDefaults(defineProps<{ modelId?: string; showId?: boolean }>(), { showId: true })

const model = computed(() => findModel(props.modelId))
const name = computed(() => model.value?.display_name || shortModelId(props.modelId))
const external = computed(() => model.value?.external_model_id || '')
const tooltip = computed(() => {
  if (!props.modelId) return '-'
  const m = model.value
  if (!m) return `注册表 ID：${props.modelId}`
  return `${m.display_name}（${m.provider_name || m.provider_type}） · 外部模型 ID：${m.external_model_id} · 注册表 ID：${m.id}`
})
</script>

<template>
  <el-tooltip :content="tooltip" placement="top" :show-after="300" effect="light">
    <span class="mf-model-ref">
      <span class="mf-model-name">{{ name }}</span>
      <span v-if="showId" class="mf-model-sub">{{ external ? external + ' · ' : '' }}{{ shortModelId(modelId) }}</span>
    </span>
  </el-tooltip>
</template>

<style scoped>
.mf-model-ref {
  display: inline-flex;
  flex-direction: column;
  line-height: 1.35;
  max-width: 100%;
}
.mf-model-name {
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mf-model-sub {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
