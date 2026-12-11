<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import RequestLink from '@/components/common/RequestLink.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import { ElMessage } from 'element-plus'
import * as api from '@/api/modules/routing'
import { listModels } from '@/api/modules/models'
import { usePager } from '@/composables/usePager'
import type { AdminModel, CorrectionRateSummary, RoutingDecision } from '@/types/api'

const loading = ref(false)
const decisions = ref<RoutingDecision[]>([])
const models = ref<AdminModel[]>([])
const correctionRates = ref<CorrectionRateSummary | null>(null)

const filter = reactive({
  model_id: '',
  request_record_id: '',
  request_id: '',
  complexity: '',
  range: null as [string, string] | null
})

function decisionFilters(): api.DecisionFilter {
  return {
    model_id: filter.model_id || undefined,
    request_record_id: filter.request_record_id || undefined,
    request_id: filter.request_id || undefined,
    complexity: filter.complexity || undefined,
    from: filter.range?.[0],
    to: filter.range?.[1]
  }
}

async function loadCorrectionRates(): Promise<void> {
  try {
    correctionRates.value = await api.getCorrectionRates({
      from: filter.range?.[0],
      to: filter.range?.[1]
    })
  } catch {
    correctionRates.value = null
  }
}

const { page, size, total, reload, load } = usePager(async (limit, offset) => {
  loading.value = true
  try {
    const f = decisionFilters()
    // P2-3: 一次请求同时拿到当前页数据与总数。
    const paged = await api.listDecisionsPaged({ ...f, limit, offset })
    decisions.value = paged.items
    return paged.total
  } finally {
    loading.value = false
  }
})

function search(): void {
  reload()
  void loadCorrectionRates()
}

function complexityTag(c: string): 'success' | 'warning' | 'danger' {
  return c === 'simple' ? 'success' : c === 'medium' ? 'warning' : 'danger'
}

onMounted(async () => {
  try {
    models.value = await listModels()
  } catch {
    ElMessage.warning('模型列表加载失败')
  }
  await load()
  await loadCorrectionRates()
})
</script>

<template>
  <div class="mf-page">
    <PageHeader title="路由决策日志" description="每次 AUTO 路由的完整候选、过滤原因与评分依据（决策可追溯）">
      <template #actions>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-card style="margin-bottom: 16px">
      <el-form inline>
        <el-form-item label="模型">
          <el-select v-model="filter.model_id" clearable filterable style="width: 220px" @change="search">
            <el-option v-for="m in models" :key="m.id" :label="m.display_name" :value="m.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="RequestRecordID">
          <el-input v-model="filter.request_record_id" clearable placeholder="UUID" style="width: 260px"
                    @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="请求 ID">
          <el-input v-model="filter.request_id" clearable placeholder="业务 request_id" style="width: 200px"
                    @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="复杂度">
          <el-select v-model="filter.complexity" clearable style="width: 130px" @change="search">
            <el-option v-for="c in ['trivial', 'simple', 'medium', 'complex']" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item label="时间范围">
          <el-date-picker
            v-model="filter.range"
            type="datetimerange"
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            start-placeholder="开始"
            end-placeholder="结束"
            @change="search"
          />
        </el-form-item>
        <el-button type="primary" @click="search">查询</el-button>
      </el-form>
    </el-card>

    <el-card v-if="correctionRates" style="margin-bottom: 16px">
      <template #header>
        <div class="card-header">
          <span>误判率概览</span>
          <span class="mf-muted">
            {{ correctionRates.total_corrections }} / {{ correctionRates.total_decisions }}
            · 总体 {{ (correctionRates.rate * 100).toFixed(1) }}%
          </span>
        </div>
      </template>
      <el-table :data="correctionRates.rows" size="small">
        <el-table-column prop="complexity" label="复杂度" width="120" />
        <el-table-column prop="decisions" label="决策数" width="120" />
        <el-table-column prop="corrections" label="纠正数" width="120" />
        <el-table-column label="误判率" min-width="220">
          <template #default="{ row }">
            <el-progress :percentage="Number((row.rate * 100).toFixed(1))"
                         :color="row.rate > 0.2 ? '#f56c6c' : '#67c23a'" />
          </template>
        </el-table-column>
      </el-table>
      <div v-if="!correctionRates.rows.length" class="mf-muted" style="padding: 8px 0">
        当前时间窗内暂无决策记录
      </div>
    </el-card>

    <el-card>
      <el-table v-loading="loading" :data="decisions">
        <el-table-column label="决策" width="110">
          <template #default="{ row }"><RequestLink :decision-id="row.id" /></template>
        </el-table-column>
        <el-table-column label="复杂度" width="100">
          <template #default="{ row }">
            <el-tag size="small" :type="complexityTag(row.complexity)">{{ row.complexity }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="总分" width="80">
          <template #default="{ row }">{{ row.final_score?.toFixed(1) }}</template>
        </el-table-column>
        <el-table-column label="任务评分" width="90">
          <template #default="{ row }">{{ row.task_score?.toFixed(1) ?? '-' }}</template>
        </el-table-column>
        <el-table-column label="置信度" width="90">
          <template #default="{ row }">{{ row.task_confidence?.toFixed(2) ?? '-' }}</template>
        </el-table-column>
        <el-table-column label="预估成本" width="110">
          <template #default="{ row }"><CostAmount :value="row.estimated_cost" /></template>
        </el-table-column>
        <el-table-column label="候选" width="80" align="center">
          <template #default="{ row }">{{ row.candidates?.length ?? 0 }}</template>
        </el-table-column>
        <el-table-column prop="prompt_summary" label="Prompt 摘要" min-width="220" show-overflow-tooltip />
        <el-table-column prop="decision_reason" label="依据" min-width="240" show-overflow-tooltip />
        <el-table-column label="耗时" width="90" align="right">
          <template #default="{ row }">{{ row.duration_ms }} ms</template>
        </el-table-column>
        <el-table-column label="时间" width="160">
          <template #default="{ row }">{{ dayjs(row.decided_at).format('YYYY-MM-DD HH:mm:ss') }}</template>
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

<style scoped>
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.mf-muted {
  color: #909399;
  font-size: 12px;
}
</style>
