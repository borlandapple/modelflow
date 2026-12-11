<script setup lang="ts">
import { computed } from 'vue'
import { ElMessage } from 'element-plus'

const props = defineProps<{ data: unknown; maxHeight?: number }>()

const text = computed(() => {
  try {
    return JSON.stringify(props.data, null, 2)
  } catch {
    return String(props.data)
  }
})

async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(text.value)
    ElMessage.success('已复制')
  } catch {
    ElMessage.warning('剪贴板不可用')
  }
}
</script>

<template>
  <div class="json-viewer">
    <el-button size="small" text @click="copy">复制</el-button>
    <pre class="mf-mono" :style="{ maxHeight: (maxHeight || 320) + 'px' }">{{ text }}</pre>
  </div>
</template>

<style scoped>
.json-viewer {
  position: relative;
  background: #fafafa;
  border: 1px solid #ebeef5;
  border-radius: 4px;
  padding: 4px;
}
.json-viewer pre {
  margin: 0;
  overflow: auto;
  padding: 8px;
  white-space: pre-wrap;
  word-break: break-all;
}
.json-viewer .el-button {
  position: absolute;
  top: 4px;
  right: 8px;
  z-index: 1;
}
</style>
