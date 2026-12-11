<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import dayjs from 'dayjs'
import PageHeader from '@/components/common/PageHeader.vue'
import * as api from '@/api/modules/routing'
import type { RoutingStrategy } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('router:write')

function errMessage(e: unknown): string {
  return e instanceof Error ? e.message : '操作失败，请重试'
}

// P1-6 四级复杂度；P1-5 策略版本化（draft→publish，历史版本可回滚）。
const LEVELS = ['trivial', 'simple', 'medium', 'complex'] as const
const LEVEL_LABEL: Record<string, string> = {
  trivial: '极简 trivial', simple: '简单 simple', medium: '中等 medium', complex: '复杂 complex'
}

const loading = ref(false)
const saving = ref(false)
const actionError = ref('')
const strategy = ref<RoutingStrategy | null>(null)
const versions = ref<RoutingStrategy[]>([])
const versionLoading = ref(false)

const form = reactive({
  enabled: true,
  weights: { quality: 0.4, cost: 0.3, latency: 0.2, reliability: 0.1 },
  expected_output_tokens: { trivial: 80, simple: 200, medium: 500, complex: 1500 } as Record<string, number>,
  latency_cold_start_ms: 2000,
  max_candidates: 3,
  note: ''
})

const weightSum = computed(() =>
  form.weights.quality + form.weights.cost + form.weights.latency + form.weights.reliability
)
const sumValid = computed(() => Math.abs(weightSum.value - 1) < 1e-9)

async function loadVersions(id: string): Promise<void> {
  versionLoading.value = true
  try {
    versions.value = await api.listStrategyVersions(id)
  } finally {
    versionLoading.value = false
  }
}

async function load(): Promise<void> {
  loading.value = true
  try {
    const list = await api.listStrategies()
    strategy.value = list[0] || null
    if (strategy.value) {
      const s = strategy.value
      form.enabled = s.enabled
      form.weights = { ...s.weights }
      for (const lvl of LEVELS) {
        form.expected_output_tokens[lvl] = s.expected_output_tokens?.[lvl] ?? form.expected_output_tokens[lvl]
      }
      form.latency_cold_start_ms = s.latency_cold_start_ms
      form.max_candidates = s.max_candidates
      await loadVersions(s.id)
    }
  } finally {
    loading.value = false
  }
}

async function save(): Promise<void> {
  if (!strategy.value) return
  actionError.value = ''
  if (!sumValid.value) {
    ElMessage.error('四维权重之和必须为 1.0')
    return
  }
  saving.value = true
  try {
    // P1-5：先生成 draft，再发布使其生效（保留"保存即生效"体验）。
    const draft = await api.updateStrategy(strategy.value.id, {
      enabled: form.enabled,
      weights: form.weights,
      expected_output_tokens: form.expected_output_tokens,
      latency_cold_start_ms: form.latency_cold_start_ms,
      max_candidates: form.max_candidates,
      note: form.note
    })
    await api.publishStrategy(strategy.value.id, draft.version)
    form.note = ''
    ElMessage.success('策略已保存并发布（路由缓存即时失效）')
    await load()
  } catch (e) {
    actionError.value = `保存失败：${errMessage(e)}`
  } finally {
    saving.value = false
  }
}

async function rollback(v: RoutingStrategy): Promise<void> {
  if (!strategy.value) return
  try {
    await ElMessageBox.confirm(
      `确认将 v${v.version} 设为当前生效策略？`,
      v.status === 'draft' ? '发布草稿' : '回滚策略', { type: 'warning' }
    )
  } catch { return }
  actionError.value = ''
  saving.value = true
  try {
    await api.publishStrategy(strategy.value.id, v.version)
    ElMessage.success(`已发布 v${v.version}`)
    await load()
  } catch (e) {
    actionError.value = `发布 v${v.version} 失败：${errMessage(e)}`
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page" v-loading="loading">
    <PageHeader
      title="路由策略"
      :description="strategy
        ? `当前策略：${strategy.name}（v${strategy.version ?? '-'}，更新于 ${dayjs(strategy.updated_at).format('YYYY-MM-DD HH:mm:ss')}）`
        : '加载策略中…'"
    >
      <template #actions>
        <el-button v-if="canWrite" type="primary" :loading="saving" :disabled="!strategy" @click="save">保存并发布</el-button>
      </template>
    </PageHeader>

    <el-alert
      v-if="actionError"
      type="error"
      :closable="false"
      show-icon
      :title="actionError"
      style="margin-bottom: 16px"
    />

    <el-row :gutter="16" v-if="strategy">
      <el-col :span="14">
        <el-card>
          <template #header>评分权重（四维加权和）</template>
          <el-form label-width="120px">
            <el-form-item label="启用 AUTO 路由">
              <el-switch v-model="form.enabled" />
            </el-form-item>
            <el-form-item v-for="(label, key) in {
              quality: '质量权重',
              cost: '成本权重',
              latency: '延迟权重',
              reliability: '可靠性权重'
            }" :key="key" :label="label">
              <el-slider
                v-model="(form.weights as Record<string, number>)[key]"
                :min="0"
                :max="1"
                :step="0.05"
                show-input
                style="flex: 1"
              />
            </el-form-item>
            <el-form-item label="权重之和">
              <el-tag :type="sumValid ? 'success' : 'danger'">{{ weightSum.toFixed(2) }}</el-tag>
              <span v-if="!sumValid" style="margin-left: 8px; color: #f56c6c; font-size: 12px">
                必须等于 1.0 才能保存
              </span>
            </el-form-item>
            <el-form-item label="版本备注">
              <el-input v-model="form.note" placeholder="可选：本次修改说明" maxlength="200" />
            </el-form-item>
          </el-form>
        </el-card>
      </el-col>
      <el-col :span="10">
        <el-card>
          <template #header>复杂度 → 预期输出 Token（四级）</template>
          <el-form label-width="130px">
            <el-form-item v-for="lvl in LEVELS" :key="lvl" :label="LEVEL_LABEL[lvl]">
              <el-input-number v-model="form.expected_output_tokens[lvl]"
                               :min="16" :max="100000" :step="100" />
            </el-form-item>
          </el-form>
        </el-card>
        <el-card style="margin-top: 16px">
          <template #header>其他约束</template>
          <el-form label-width="160px">
            <el-form-item label="冷启动延迟 (ms)">
              <el-input-number v-model="form.latency_cold_start_ms" :min="100" :step="100" />
            </el-form-item>
            <el-form-item label="最大候选数（转移深度）">
              <el-input-number v-model="form.max_candidates" :min="1" :max="10" />
            </el-form-item>
          </el-form>
          <el-alert
            v-if="Object.keys(strategy.quality_scores).length"
            type="info"
            :closable="false"
            title="存在静态质量分覆盖；P08 质量历史接入后自动让位"
          />
        </el-card>
      </el-col>
    </el-row>

    <el-card v-if="strategy" style="margin-top: 16px" v-loading="versionLoading">
      <template #header>版本历史（draft → publish，回滚即重新发布历史版本）</template>
      <el-table :data="versions" size="small" row-key="version">
        <el-table-column label="版本" width="90">
          <template #default="{ row }">v{{ row.version }}</template>
        </el-table-column>
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag :type="row.status === 'published' ? 'success' : row.status === 'draft' ? 'warning' : 'info'">
              {{ row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="创建时间" width="180">
          <template #default="{ row }">
            {{ row.created_at ? dayjs(row.created_at).format('YYYY-MM-DD HH:mm:ss') : '-' }}
          </template>
        </el-table-column>
        <el-table-column label="备注" prop="note" min-width="180" />
        <el-table-column label="操作" width="120" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="canWrite && row.status !== 'published'"
              link
              type="primary"
              :loading="saving"
              @click="rollback(row)"
            >
              {{ row.status === 'draft' ? '发布' : '回滚' }}
            </el-button>
            <el-tag v-else type="success" size="small">当前生效</el-tag>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
