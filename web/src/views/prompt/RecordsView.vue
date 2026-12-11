<script setup lang="ts">
import { onMounted, ref } from 'vue'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import TokenNumber from '@/components/common/TokenNumber.vue'
import * as api from '@/api/modules/prompts'
import type { OptimizationRun } from '@/types/api'

const loading = ref(false)
const runs = ref<OptimizationRun[]>([])

async function load(): Promise<void> {
  loading.value = true
  try {
    runs.value = await api.listOptimizations(100, 0)
  } finally {
    loading.value = false
  }
}

function savingsPct(row: OptimizationRun): string {
  if (!row.original_tokens) return '-'
  return ((row.tokens_saved / row.original_tokens) * 100).toFixed(1) + '%'
}

function money(value?: number): string {
  if (value === undefined || value === null) return '-'
  return `${value >= 0 ? '' : '-'}$${Math.abs(value).toFixed(6)}`
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="优化记录" description="真实请求的 Prompt 优化运行历史（request_id 可追溯决策链）">
      <template #actions>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-card>
      <el-table v-loading="loading" :data="runs">
        <el-table-column prop="request_id" label="Request ID" min-width="200" show-overflow-tooltip>
          <template #default="{ row }"><span class="mf-mono">{{ row.request_id }}</span></template>
        </el-table-column>
        <el-table-column label="状态" width="110">
          <template #default="{ row }"><StatusBadge :status="row.status" /></template>
        </el-table-column>
        <el-table-column label="原始" width="90" align="right">
          <template #default="{ row }"><TokenNumber :value="row.original_tokens" /></template>
        </el-table-column>
        <el-table-column label="优化后" width="90" align="right">
          <template #default="{ row }"><TokenNumber :value="row.optimized_tokens" /></template>
        </el-table-column>
        <el-table-column label="节省率" width="90" align="right">
          <template #default="{ row }">
            <strong style="color: #67c23a">{{ savingsPct(row) }}</strong>
          </template>
        </el-table-column>
        <el-table-column label="毛节省" width="110" align="right">
          <template #default="{ row }">{{ money(row.gross_saving) }}</template>
        </el-table-column>
        <el-table-column label="优化成本" width="110" align="right">
          <template #default="{ row }">{{ money(row.optimization_cost) }}</template>
        </el-table-column>
        <el-table-column label="净收益" width="110" align="right">
          <template #default="{ row }">
            <strong :style="{ color: (row.net_saving ?? 0) >= 0 ? '#67c23a' : '#f56c6c' }">
              {{ money(row.net_saving) }}
            </strong>
          </template>
        </el-table-column>
        <el-table-column prop="validation_status" label="验证" width="110" />
        <el-table-column prop="rollback_reason" label="回滚原因" min-width="160" show-overflow-tooltip />
        <el-table-column prop="rule_version" label="规则版本" width="110" />
        <el-table-column label="时间" width="170">
          <template #default="{ row }">{{ dayjs(row.created_at).format('YYYY-MM-DD HH:mm:ss') }}</template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
