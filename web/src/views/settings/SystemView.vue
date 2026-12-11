<script setup lang="ts">
import { onMounted, ref } from 'vue'
import PageHeader from '@/components/common/PageHeader.vue'
import * as systemApi from '@/api/modules/system'
import type { HealthResult, PublicConfig } from '@/types/api'

const loading = ref(false)
const config = ref<PublicConfig | null>(null)
const health = ref<HealthResult | null>(null)
const ready = ref<HealthResult | null>(null)

onMounted(async () => {
  loading.value = true
  try {
    const [cfg, h, r] = await Promise.all([
      systemApi.fetchPublicConfig(),
      systemApi.fetchHealth(),
      systemApi.fetchReady()
    ])
    config.value = cfg
    health.value = h
    ready.value = r
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader title="系统设置" :description="config ? `${config.app_name} v${config.version}` : '加载中…'" />

    <el-card v-if="config" style="margin-bottom: 16px">
      <template #header>特性开关（只读；修改需重启服务并设置对应环境变量）</template>
      <el-descriptions :column="2" border>
        <el-descriptions-item v-for="(v, k) in config.features" :key="k" :label="k">
          <el-tag size="small" :type="v ? 'success' : 'info'">{{ v ? 'ON' : 'OFF' }}</el-tag>
        </el-descriptions-item>
      </el-descriptions>
      <div style="margin-top: 8px; color: #909399; font-size: 12px">
        如 MOMELFLOW_FEATURE_QUALITY_ENGINE=false 可关闭质量引擎；
        MOMELFLOW_SECURITY_ADMIN_AUTH_ENFORCED=false 可关闭管理 API 强制鉴权（开发冒烟用）。
      </div>
    </el-card>

    <el-row :gutter="16" v-if="health || ready">
      <el-col :span="12">
        <el-card>
          <template #header>/health</template>
          <el-descriptions :column="1" border size="small">
            <el-descriptions-item label="status">
              <el-tag size="small" :type="health?.status === 'ok' ? 'success' : 'warning'">{{ health?.status }}</el-tag>
            </el-descriptions-item>
            <el-descriptions-item label="version">{{ health?.version }}</el-descriptions-item>
            <el-descriptions-item label="time">{{ health?.time }}</el-descriptions-item>
          </el-descriptions>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card>
          <template #header>/ready 依赖检查</template>
          <el-descriptions :column="1" border size="small">
            <el-descriptions-item v-for="(v, k) in ready?.checks || {}" :key="k" :label="k">
              <el-tag size="small" :type="v === 'ok' ? 'success' : 'danger'">{{ v }}</el-tag>
            </el-descriptions-item>
          </el-descriptions>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>
