<script setup lang="ts">
// 模型标签 + 能力 Badge（README TASK-P09-013 ModelTag）。
defineProps<{ name: string; capabilities?: string[] }>()

const capLabels: Record<string, string> = {
  supports_code: 'code',
  supports_json_output: 'json',
  supports_tools: 'tools',
  supports_images: 'vision',
  supports_reasoning: 'reasoning'
}
</script>

<template>
  <span class="model-tag">
    <strong>{{ name }}</strong>
    <el-tag v-for="c in capabilities || []" :key="c" size="small" effect="plain" class="cap">
      {{ capLabels[c] || c }}
    </el-tag>
  </span>
</template>

<style scoped>
.model-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.cap {
  transform: scale(0.85);
}
</style>
