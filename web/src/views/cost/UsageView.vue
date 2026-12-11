<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import TokenNumber from '@/components/common/TokenNumber.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import * as api from '@/api/modules/cost'
import { listModels } from '@/api/modules/models'
import { usePager } from '@/composables/usePager'
import type { AdminModel, UsageRecord } from '@/types/api'

const loading = ref(false)
const records = ref<UsageRecord[]>([])
const filter = reactive({ range: null as [string, string] | null, model_id: '' })
const models = ref<AdminModel[]>([])

function usageFilters(): api.UsageFilter {
  return {
    start_time: filter.range?.[0],
    end_time: filter.range?.[1],
    model_id: filter.model_id || undefined
  }
}

const { page, size, total, reload, load } = usePager(async (limit, offset) => {
  loading.value = true
  try {
    const f = usageFilters()
    // P2-3: 一次请求同时拿到当前页数据与总数。
    const paged = await api.listUsagePaged({ ...f, limit, offset })
    records.value = paged.items
    return paged.total
  } finally {
    loading.value = false
  }
})

function search(): void {
  reload()
}

function precisionType(p: string): 'success' | 'info' | 'warning' {
  return p === 'PRECISE_PROVIDER' ? 'success' : p === 'ESTIMATED' ? 'warning' : 'info'
}

onMounted(async () => {
  try {
    models.value = await listModels()
  } catch {
    /* 拦截器已提示 */
  }
  await load()
})
</script>

<template>
  <div class="mf-page">
    <PageHeader title="Usage 统计" description="Token 用量账本明细（每次成功计费调用一条；精度标记反映数据来源）">
      <template #actions>
        <el-select v-model="filter.model_id" clearable filterable placeholder="按模型筛选"
                   style="width: 190px; margin-right: 8px" @change="search">
          <el-option v-for="m in models" :key="m.id" :label="m.display_name" :value="m.id" />
        </el-select>
        <el-date-picker
          v-model="filter.range"
          type="datetimerange"
          value-format="YYYY-MM-DDTHH:mm:ssZ"
          start-placeholder="开始"
          end-placeholder="结束"
          style="margin-right: 8px"
        />
        <el-button @click="search">查询</el-button>
      </template>
    </PageHeader>

    <el-card>
      <el-table v-loading="loading" :data="records" size="small">
        <el-table-column label="时间" width="170">
          <template #default="{ row }">{{ dayjs(row.recorded_at).format('MM-DD HH:mm:ss') }}</template>
        </el-table-column>
        <el-table-column label="Request" min-width="220" show-overflow-tooltip>
          <template #default="{ row }"><span class="mf-mono">{{ row.request_id }}</span></template>
        </el-table-column>
        <el-table-column label="输入" width="90" align="right">
          <template #default="{ row }"><TokenNumber :value="row.input_tokens" /></template>
        </el-table-column>
        <el-table-column label="缓存命中" width="100" align="right">
          <template #default="{ row }">
            <el-tooltip content="包含在输入 Token 中，按模型缓存价计费" placement="top">
              <span><TokenNumber :value="row.cached_tokens ?? 0" /></span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column label="输出" width="90" align="right">
          <template #default="{ row }"><TokenNumber :value="row.output_tokens" /></template>
        </el-table-column>
        <el-table-column label="合计" width="90" align="right">
          <template #default="{ row }"><TokenNumber :value="row.total_tokens" /></template>
        </el-table-column>
        <el-table-column label="优化成本" width="110" align="right">
          <template #default="{ row }"><CostAmount :value="row.optimization_cost" /></template>
        </el-table-column>
        <el-table-column label="精度" width="150">
          <template #default="{ row }">
            <el-tag size="small" :type="precisionType(row.token_precision)">{{ row.token_precision }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="模型" min-width="140">
          <template #default="{ row }"><span class="mf-mono">{{ row.model_id.slice(0, 8) }}</span></template>
        </el-table-column>
      </el-table>
      <el-pagination
        style="margin-top: 14px; justify-content: flex-end"
        background
        layout="total, sizes, prev, pager, next, jumper"
        :total="total"
        :page-sizes="[20, 50, 100]"
        v-model:current-page="page"
        v-model:page-size="size"
        @current-change="load"
        @size-change="reload"
      />
    </el-card>
  </div>
</template>
