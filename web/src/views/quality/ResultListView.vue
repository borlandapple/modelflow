<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import JsonViewer from '@/components/common/JsonViewer.vue'
import ModelRef from '@/components/common/ModelRef.vue'
import * as api from '@/api/modules/quality'
import { usePager } from '@/composables/usePager'
import { useModelNames, modelLabel, shortModelId } from '@/composables/useModelNames'
import type { AdminModel, QualityRecord } from '@/types/api'

const loading = ref(false)
const records = ref<QualityRecord[]>([])
const filter = reactive({ model_id: '', passed: '' as '' | 'true' | 'false', request_id: '' })
const { models } = useModelNames()
const filteredModels = ref<AdminModel[]>([])
watch(models, (list) => { filteredModels.value = [...list] }, { immediate: true })
function filterModel(query: string): void {
  const q = query.trim().toLowerCase()
  filteredModels.value = q
    ? models.value.filter(m => m.id.toLowerCase().includes(q) || m.display_name.toLowerCase().includes(q) || m.external_model_id.toLowerCase().includes(q))
    : [...models.value]
}

const drawerVisible = ref(false)
const current = ref<QualityRecord | null>(null)

function categoryTag(c: string): 'success' | 'danger' | 'warning' | 'info' {
  if (!c) return 'success'
  if (c === 'PARTIAL_OK' || c === 'UNKNOWN') return 'warning'
  if (c === 'SEMANTIC_POOR') return 'info'
  return 'danger'
}

const actionLabels: Record<string, string> = {
  accept: '接受',
  retry_same_model: '同模型重试',
  upgrade_model: '升级模型',
  change_prompt_strategy: '调整 Prompt 策略',
  human_review: '人工复核',
  reject: '拒绝',
  stop: '停止'
}

function qualityFilters(): api.QualityFilter {
  return {
    model_id: filter.model_id || undefined,
    request_id: filter.request_id || undefined,
    passed: filter.passed === '' ? undefined : filter.passed === 'true'
  }
}

const { page, size, total, reload, load } = usePager(async (limit, offset) => {
  loading.value = true
  try {
    const f = qualityFilters()
    // P2-3: 一次请求同时拿到当前页数据与总数。
    const paged = await api.listQualityResultsPaged({ ...f, limit, offset })
    records.value = paged.items
    return paged.total
  } finally {
    loading.value = false
  }
})

function search(): void {
  reload()
}

function openDetail(row: QualityRecord): void {
  current.value = row
  drawerVisible.value = true
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="质量评估记录" description="模型输出的结构 / 规则 / 代码检查结果与升级决策">
      <template #actions>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-card style="margin-bottom: 16px">
      <el-form inline>
        <el-form-item label="模型">
          <el-select v-model="filter.model_id" clearable filterable :filter-method="filterModel" placeholder="名称 / 外部 ID / UUID"
                     style="width: 280px" @change="search">
            <el-option v-for="m in filteredModels" :key="m.id" :label="modelLabel(m.id)" :value="m.id">
              <span>{{ m.display_name }}</span>
              <span class="mf-model-option-id">{{ m.external_model_id }} · {{ shortModelId(m.id) }}</span>
            </el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="Request">
          <el-input v-model="filter.request_id" clearable style="width: 220px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="结果">
          <el-select v-model="filter.passed" style="width: 120px" @change="search">
            <el-option label="全部" value="" />
            <el-option label="通过" value="true" />
            <el-option label="未通过" value="false" />
          </el-select>
        </el-form-item>
        <el-button type="primary" @click="search">查询</el-button>
      </el-form>
    </el-card>

    <el-card>
      <el-table v-loading="loading" :data="records" @row-dblclick="openDetail">
        <el-table-column label="模型" min-width="200">
          <template #default="{ row }"><ModelRef :model-id="row.model_id" :show-id="false" /></template>
        </el-table-column>
        <el-table-column label="得分" width="80" align="right">
          <template #default="{ row }">{{ row.score.toFixed(1) }}</template>
        </el-table-column>
        <el-table-column label="分类" width="150">
          <template #default="{ row }">
            <el-tag size="small" :type="categoryTag(row.failure_category)">
              {{ row.failure_category || '通过' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="升级决策" width="170">
          <template #default="{ row }">
            <el-tag size="small" :type="row.upgrade_decision === 'CONTINUE' ? 'info' : 'warning'" effect="plain">
              {{ row.upgrade_decision }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="建议动作" width="150">
          <template #default="{ row }">
            <el-tag size="small" :type="row.suggested_action === 'accept' ? 'success' : 'warning'" effect="plain">
              {{ actionLabels[row.suggested_action] || row.suggested_action || '-' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="检查摘要" min-width="280" show-overflow-tooltip>
          <template #default="{ row }">
            {{ row.details?.filter((d: any) => !d.passed && !d.skipped).map((d: any) => d.name).join(', ') || '全部通过' }}
          </template>
        </el-table-column>
        <el-table-column label="耗时" width="80" align="right">
          <template #default="{ row }">{{ row.duration_ms }} ms</template>
        </el-table-column>
        <el-table-column label="时间" width="170">
          <template #default="{ row }">{{ dayjs(row.evaluated_at).format('YYYY-MM-DD HH:mm:ss') }}</template>
        </el-table-column>
        <el-table-column label="操作" width="80">
          <template #default="{ row }">
            <el-button size="small" text type="primary" @click="openDetail(row)">详情</el-button>
          </template>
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

    <el-drawer v-model="drawerVisible" title="质量评估详情" size="560px">
      <template v-if="current">
        <el-descriptions :column="2" border size="small" style="margin-bottom: 12px">
          <el-descriptions-item label="得分">{{ current.score.toFixed(2) }}</el-descriptions-item>
          <el-descriptions-item label="通过">
            <el-tag size="small" :type="current.passed ? 'success' : 'danger'">
              {{ current.passed ? '是' : '否' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="模型"><ModelRef :model-id="current.model_id" /></el-descriptions-item>
          <el-descriptions-item label="失败分类">{{ current.failure_category || '-' }}</el-descriptions-item>
          <el-descriptions-item label="升级决策">{{ current.upgrade_decision }}</el-descriptions-item>
          <el-descriptions-item label="建议动作">{{ (current.suggested_action && actionLabels[current.suggested_action]) || current.suggested_action || '-' }}</el-descriptions-item>
          <el-descriptions-item label="任务类型">{{ current.task_type || '-' }}</el-descriptions-item>
          <el-descriptions-item label="复杂度">{{ current.complexity || '-' }}</el-descriptions-item>
          <el-descriptions-item label="Call Record" :span="2">
            <span class="mf-mono">{{ current.call_record_id }}</span>
          </el-descriptions-item>
        </el-descriptions>

        <h4 style="margin: 12px 0 8px">检查项明细</h4>
        <el-table :data="current.details" size="small">
          <el-table-column prop="section" label="段" width="100" />
          <el-table-column prop="name" label="检查" min-width="150" />
          <el-table-column label="结果" width="80">
            <template #default="{ row }">
              <el-tag v-if="row.skipped" size="small" type="info">跳过</el-tag>
              <el-tag v-else size="small" :type="row.passed ? 'success' : 'danger'">
                {{ row.passed ? '通过' : '失败' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="detail" label="说明" min-width="200" show-overflow-tooltip />
        </el-table>

        <h4 style="margin: 12px 0 8px">原始 JSON</h4>
        <JsonViewer :data="current" :max-height="240" />
      </template>
    </el-drawer>
  </div>
</template>

<style scoped>
.mf-model-option-id {
  float: right;
  margin-left: 16px;
  font-size: 11px;
  color: var(--el-text-color-secondary);
}
</style>
