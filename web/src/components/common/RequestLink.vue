<script setup lang="ts">
// 决策详情链接（点击跳转到路由决策追溯页）。
defineProps<{ decisionId: string; label?: string }>()
</script>

<template>
  <router-link v-if="decisionId" :to="`/decisions/${decisionId}`" class="req-link">
    {{ label || decisionId.slice(0, 8) }}
  </router-link>
  <span v-else class="muted">-</span>
</template>

<style scoped>
.req-link {
  color: #409eff;
  text-decoration: none;
}
.req-link:hover {
  text-decoration: underline;
}
.muted {
  color: #c0c4cc;
}
</style>
