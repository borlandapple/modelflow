<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import dayjs from 'dayjs'
import { ElMessage } from 'element-plus'
import { ArrowLeft } from '@element-plus/icons-vue'
import PageHeader from '@/components/common/PageHeader.vue'
import ScoreBar from '@/components/common/ScoreBar.vue'
import CostAmount from '@/components/common/CostAmount.vue'
import JsonViewer from '@/components/common/JsonViewer.vue'
import * as api from '@/api/modules/routing'
import type { CorrectionType, RoutingDecision } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('router:write')

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const decision = ref<RoutingDecision | null>(null)

// M1：结构化信号明细 + 人工纠正上报。
const signalItems = computed(() => {
  const s = decision.value?.signals
  if (!s) return []
  return [
    { key: 'long_prompt', label: '长提示', on: s.long_prompt },
    { key: 'needs_code', label: '代码', on: s.needs_code },
    { key: 'multi_step', label: '多步骤', on: s.multi_step },
    { key: 'needs_json', label: '结构化输出', on: s.needs_json },
    { key: 'needs_tools', label: '工具调用', on: s.needs_tools },
    { key: 'needs_vision', label: '视觉', on: s.needs_vision }
  ]
})
const correctionType = ref<CorrectionType>('model_switch')
const correctionNote = ref('')
const submitting = ref(false)

async function submitCorrection(): Promise<void> {
  if (!decision.value) return
  submitting.value = true
  try {
    await api.submitCorrection(decision.value.id, {
      correction_type: correctionType.value,
      note: correctionNote.value || undefined
    })
    ElMessage.success('纠正信号已记录，将计入误判率统计')
    correctionNote.value = ''
  } catch {
    ElMessage.error('纠正上报失败')
  } finally {
    submitting.value = false
  }
}

// 详情页为隐藏路由，侧边栏不会高亮"路由决策"，用户容易迷路；显式提供返回入口。
// 若浏览器历史中上一跳就是决策列表，优先回退（保留列表的筛选/分页状态）；否则直接回列表。
function goBack() {
  if (window.history.state?.back) {
    router.back()
  } else {
    router.push({ name: 'DecisionList' })
  }
}

onMounted(async () => {
  loading.value = true
  try {
    decision.value = await api.getDecision(route.params.id as string)
  } catch {
    ElMessage.error('决策不存在或加载失败')
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader :title="decision ? `决策详情 ${decision.id.slice(0, 8)}` : '决策详情'" :description="decision?.decision_reason">
      <template #actions>
        <el-button :icon="ArrowLeft" @click="goBack">返回决策列表</el-button>
      </template>
    </PageHeader>

    <template v-if="decision">
      <el-descriptions :column="4" border style="margin-bottom: 16px">
        <el-descriptions-item label="复杂度">{{ decision.complexity }}</el-descriptions-item>
        <el-descriptions-item label="总分">{{ decision.final_score?.toFixed(2) }}</el-descriptions-item>
        <el-descriptions-item label="预估成本"><CostAmount :value="decision.estimated_cost" /></el-descriptions-item>
        <el-descriptions-item label="决策耗时">{{ decision.duration_ms }} ms</el-descriptions-item>
        <el-descriptions-item label="任务评分">{{ decision.task_score?.toFixed(1) ?? '-' }}</el-descriptions-item>
        <el-descriptions-item label="置信度">
          {{ decision.task_confidence != null ? decision.task_confidence.toFixed(2) : '-' }}
          <el-tag v-if="decision.confidence_level" size="small" effect="plain" style="margin-left: 6px">
            {{ decision.confidence_level }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="信号数">{{ decision.signal_count ?? '-' }}</el-descriptions-item>
        <el-descriptions-item label="学习模式">
          {{ decision.bandit_mode || '-' }}
          <span v-if="decision.bandit_score" class="mf-mono">({{ decision.bandit_score.toFixed(1) }})</span>
        </el-descriptions-item>
        <el-descriptions-item label="选中模型 ID" :span="2">{{ decision.selected_model_id }}</el-descriptions-item>
        <el-descriptions-item label="Trace" :span="2">{{ decision.trace_id || '-' }}</el-descriptions-item>
        <el-descriptions-item v-if="decision.prompt_summary" label="Prompt 摘要" :span="4">
          {{ decision.prompt_summary }}
        </el-descriptions-item>
      </el-descriptions>

      <el-card v-if="decision.signals" style="margin-bottom: 16px">
        <template #header>复杂度信号明细</template>
        <div class="signal-grid">
          <el-tag v-for="s in signalItems" :key="s.key" :type="s.on ? 'warning' : 'info'" size="small" effect="plain">
            {{ s.label }}{{ s.on ? ' ✓' : '' }}
          </el-tag>
          <span class="mf-mono">input_tokens={{ decision.signals.input_tokens }}</span>
        </div>
      </el-card>

      <el-card style="margin-bottom: 16px">
        <template #header>人工纠正（误判反馈）</template>
        <p class="mf-muted">
          若该决策选错模型或需要重提，请标记纠正；「切换模型 / 重提请求」计入误判率，其余仅作标注。
        </p>
        <div class="correction-form">
          <el-select v-model="correctionType" style="width: 200px">
            <el-option label="切换模型（计入误判）" value="model_switch" />
            <el-option label="重提请求（计入误判）" value="request_retry" />
            <el-option label="调整 Prompt" value="prompt_change" />
            <el-option label="人工复核" value="manual_review" />
          </el-select>
          <el-input v-model="correctionNote" placeholder="备注（可选）" style="width: 320px" />
          <el-button v-if="canWrite" type="primary" :loading="submitting" @click="submitCorrection">提交纠正</el-button>
        </div>
      </el-card>

      <el-card>
        <template #header>候选模型（按总分排序；被排除项置灰）</template>
        <el-table :data="decision.candidates" row-key="model_id">
          <el-table-column type="expand">
            <template #default="{ row }">
              <div style="padding: 8px 24px">
                <JsonViewer v-if="row.scores" :data="row.scores" :max-height="180" />
                <el-text v-else type="info">未进入评分阶段（已被过滤）</el-text>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="" width="60">
            <template #default="{ row }">
              <el-icon v-if="row.model_id === decision!.selected_model_id" color="#67c23a" size="18">
                <Select />
              </el-icon>
            </template>
          </el-table-column>
          <el-table-column prop="model_name" label="模型" min-width="180">
            <template #default="{ row }">
              <span :class="{ dimmed: !!row.excluded_reason }">
                {{ row.model_name }} <span class="mf-mono">({{ row.external_model }})</span>
              </span>
            </template>
          </el-table-column>
          <el-table-column label="过滤原因" min-width="200">
            <template #default="{ row }">
              <el-tag v-if="row.excluded_reason" type="danger" size="small" effect="plain">
                {{ row.excluded_reason }}
              </el-tag>
              <span v-else class="dimmed">通过全部过滤</span>
            </template>
          </el-table-column>
          <el-table-column label="质量" width="110">
            <template #default="{ row }"><ScoreBar :score="row.scores?.quality" /></template>
          </el-table-column>
          <el-table-column label="成本" width="110">
            <template #default="{ row }"><ScoreBar :score="row.scores?.cost" /></template>
          </el-table-column>
          <el-table-column label="延迟" width="110">
            <template #default="{ row }"><ScoreBar :score="row.scores?.latency" /></template>
          </el-table-column>
          <el-table-column label="可靠性" width="110">
            <template #default="{ row }"><ScoreBar :score="row.scores?.reliability" /></template>
          </el-table-column>
          <el-table-column label="总分" width="110">
            <template #default="{ row }"><ScoreBar :score="row.scores?.total" /></template>
          </el-table-column>
          <el-table-column label="预估成本" width="110">
            <template #default="{ row }"><CostAmount :value="row.estimated_cost" /></template>
          </el-table-column>
          <el-table-column label="预估延迟" width="100">
            <template #default="{ row }">{{ row.estimated_latency_ms }} ms</template>
          </el-table-column>
        </el-table>
        <div style="margin-top: 8px; color: #909399; font-size: 12px">
          决策时间 {{ dayjs(decision.decided_at).format('YYYY-MM-DD HH:mm:ss') }}
        </div>
      </el-card>
    </template>
  </div>
</template>

<style scoped>
.dimmed {
  color: #c0c4cc;
}
.signal-grid {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.signal-grid .mf-mono {
  color: #909399;
  font-size: 12px;
}
.correction-form {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}
.mf-muted {
  color: #909399;
  font-size: 13px;
  margin: 0 0 12px;
}
</style>
