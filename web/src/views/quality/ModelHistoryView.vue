<script setup lang="ts">
import { onMounted, ref } from 'vue'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import ModelRef from '@/components/common/ModelRef.vue'
import * as api from '@/api/modules/quality'
import { useModelNames, modelLabel, shortModelId } from '@/composables/useModelNames'
import type { AdminModel, ModelAggregate, QualityRecord } from '@/types/api'

const loading = ref(false)
const stats = ref<ModelAggregate[]>([])

const historyModelId = ref('')
const aggregate = ref<ModelAggregate | null>(null)
const recent = ref<QualityRecord[]>([])
const historyLoading = ref(false)
const { models: allModels, reloadNames } = useModelNames()
function filterModel(query: string): void {
  const q = query.trim().toLowerCase()
  if (!q) { filteredModels.value = [...allModels.value]; return }
  filteredModels.value = allModels.value.filter(m =>
    m.id.toLowerCase().includes(q) || m.display_name.toLowerCase().includes(q) || m.external_model_id.toLowerCase().includes(q))
}
const filteredModels = ref<AdminModel[]>([])

async function loadStats(): Promise<void> {
  loading.value = true
  try {
    await reloadNames()
    filteredModels.value = [...allModels.value]
    stats.value = await api.qualityStats()
  } finally {
    loading.value = false
  }
}

async function loadHistory(): Promise<void> {
  if (!historyModelId.value) return
  historyLoading.value = true
  try {
    const h = await api.qualityHistory(historyModelId.value)
    aggregate.value = h.aggregate
    recent.value = h.recent || []
  } finally {
    historyLoading.value = false
  }
}

function pick(modelId: string): void {
  historyModelId.value = modelId
  void loadHistory()
}

onMounted(loadStats)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="模型质量表现" description="质量历史近 30 天聚合（成功率 / 平均分）；下方单模型钻取最近 50 条窗口" />

    <el-card style="margin-bottom: 16px">
      <el-form inline>
        <el-form-item label="模型">
          <el-select v-model="historyModelId" clearable filterable :filter-method="filterModel"
                     placeholder="名称 / 外部 ID / UUID" style="width: 300px" @change="pick">
            <el-option v-for="m in filteredModels" :key="m.id" :label="modelLabel(m.id)" :value="m.id">
              <span>{{ m.display_name }}</span>
              <span class="mf-model-option-id">{{ m.external_model_id }} · {{ shortModelId(m.id) }}</span>
            </el-option>
          </el-select>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card>
      <el-table v-loading="loading" :data="stats" @row-click="(r: ModelAggregate) => pick(r.model_id)">
        <el-table-column label="模型" min-width="260">
          <template #default="{ row }"><ModelRef :model-id="row.model_id" :show-id="false" /></template>
        </el-table-column>
        <el-table-column prop="samples" label="样本数" width="100" align="right" />
        <el-table-column label="成功率" width="140">
          <template #default="{ row }">
            <el-progress :percentage="Number((row.pass_rate * 100).toFixed(1))" :stroke-width="14"
                         :color="row.pass_rate >= 0.9 ? '#67c23a' : row.pass_rate >= 0.7 ? '#e6a23c' : '#f56c6c'" />
          </template>
        </el-table-column>
        <el-table-column label="平均分" width="100" align="right">
          <template #default="{ row }">{{ row.avg_score.toFixed(1) }}</template>
        </el-table-column>
        <el-table-column label="失败分布" min-width="240">
          <template #default="{ row }">
            <el-tag
              v-for="[cat, n] in Object.entries(row.failures_by_category || {})"
              :key="cat"
              size="small"
              type="danger"
              effect="plain"
              style="margin: 2px"
            >
              {{ cat }} × {{ n }}
            </el-tag>
            <span v-if="!Object.keys(row.failures_by_category || {}).length" style="color: #909399">无失败</span>
          </template>
        </el-table-column>
      </el-table>
      <div class="tip">点击行钻取单模型历史</div>
    </el-card>

    <el-card v-if="historyModelId" style="margin-top: 16px" v-loading="historyLoading">
      <template #header>
        模型历史：
        <ModelRef :model-id="historyModelId" />
      </template>

      <el-descriptions v-if="aggregate" :column="4" border size="small" style="margin-bottom: 12px">
        <el-descriptions-item label="窗口样本">{{ aggregate.samples }}</el-descriptions-item>
        <el-descriptions-item label="通过率">{{ (aggregate.pass_rate * 100).toFixed(1) }}%</el-descriptions-item>
        <el-descriptions-item label="平均分">{{ aggregate.avg_score.toFixed(1) }}</el-descriptions-item>
        <el-descriptions-item label="失败类型">
          {{ Object.keys(aggregate.failures_by_category || {}).length || 0 }} 种
        </el-descriptions-item>
      </el-descriptions>

      <el-table :data="recent" size="small">
        <el-table-column label="得分" width="80" align="right">
          <template #default="{ row }">{{ row.score.toFixed(1) }}</template>
        </el-table-column>
        <el-table-column label="结果" width="100">
          <template #default="{ row }"><StatusBadge :status="row.passed ? 'succeeded' : 'failed'" /></template>
        </el-table-column>
        <el-table-column prop="failure_category" label="分类" width="160">
          <template #default="{ row }">{{ row.failure_category || '-' }}</template>
        </el-table-column>
        <el-table-column prop="upgrade_decision" label="决策" width="170" />
        <el-table-column prop="suggested_action" label="建议动作" width="160">
          <template #default="{ row }">{{ row.suggested_action || '-' }}</template>
        </el-table-column>
        <el-table-column label="时间" width="170">
          <template #default="{ row }">{{ dayjs(row.evaluated_at).format('YYYY-MM-DD HH:mm:ss') }}</template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<style scoped>
.tip {
  margin-top: 8px;
  font-size: 12px;
  color: #909399;
}
.mf-model-option-id {
  float: right;
  margin-left: 16px;
  font-size: 11px;
  color: var(--el-text-color-secondary);
}
</style>
