<script setup lang="ts">
// 原始 vs 优化 双栏对比（非行级 diff，P09 演练页用）。
import type { ChatMessage } from '@/types/api'

defineProps<{
  original: ChatMessage[]
  optimized: ChatMessage[]
  originalTokens?: number
  optimizedTokens?: number
}>()
</script>

<template>
  <div class="diff-grid">
    <div class="pane">
      <div class="pane-head">
        原始 <el-tag size="small" type="info">{{ originalTokens ?? '?' }} tokens</el-tag>
      </div>
      <div v-for="(m, i) in original" :key="i" class="msg">
        <el-tag size="small" effect="plain">{{ m.role }}</el-tag>
        <pre>{{ m.content }}</pre>
      </div>
    </div>
    <div class="pane">
      <div class="pane-head">
        优化后 <el-tag size="small" type="success">{{ optimizedTokens ?? '?' }} tokens</el-tag>
      </div>
      <div v-for="(m, i) in optimized" :key="i" class="msg">
        <el-tag size="small" effect="plain">{{ m.role }}</el-tag>
        <pre>{{ m.content }}</pre>
      </div>
    </div>
  </div>
</template>

<style scoped>
.diff-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}
.pane {
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 6px;
  padding: 12px;
  min-height: 120px;
}
.pane-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  margin-bottom: 8px;
}
.msg {
  margin-bottom: 8px;
}
.msg pre {
  margin: 4px 0 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 12px;
  color: #606266;
  background: #fafafa;
  padding: 6px 8px;
  border-radius: 4px;
}
</style>
