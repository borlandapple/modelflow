<script setup lang="ts">
import { useRouter } from 'vue-router'

defineProps<{ code: number; text: string }>()
const router = useRouter()
</script>

<template>
  <div class="status-page">
    <div class="code">{{ code }}</div>
    <div class="text">{{ text }}</div>
    <el-button type="primary" @click="router.push('/dashboard')">返回首页</el-button>
  </div>
</template>

<style scoped>
.status-page {
  height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 16px;
}
.code {
  font-size: 96px;
  font-weight: 700;
  color: #c0c4cc;
}
.text {
  color: #909399;
}
</style>
