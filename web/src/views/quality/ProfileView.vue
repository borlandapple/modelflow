<script setup lang="ts">
import { useAuthStore } from '@/stores/auth'
import { onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import PageHeader from '@/components/common/PageHeader.vue'
import JsonViewer from '@/components/common/JsonViewer.vue'
import ModelRef from '@/components/common/ModelRef.vue'
import * as api from '@/api/modules/quality'
import { useModelNames, modelLabel, shortModelId } from '@/composables/useModelNames'
import type { AdminModel, QualityProfile } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('quality:write')

const loading = ref(false)
const profiles = ref<QualityProfile[]>([])
const filter = reactive({ tenant_id: '', model_id: '', task_type: '', complexity: '' })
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
const current = ref<QualityProfile | null>(null)

const weightDialog = ref(false)
const savingWeights = ref(false)
const weightForm = reactive({ tenant_id: '', model_id: '', task_type: 'general', complexity: '', weightsText: '' })

async function load(): Promise<void> {
  loading.value = true
  try {
    profiles.value = await api.listProfiles({
      tenant_id: filter.tenant_id || undefined,
      model_id: filter.model_id || undefined,
      task_type: filter.task_type || undefined,
      complexity: filter.complexity || undefined,
      limit: 100
    })
  } catch (e) {
    ElMessage.error('加载画像失败：' + (e as Error).message)
  } finally {
    loading.value = false
  }
}

async function refresh(row: QualityProfile): Promise<void> {
  try {
    await api.refreshProfile({
      tenant_id: row.tenant_id,
      model_id: row.model_id,
      task_type: row.task_type,
      complexity: row.complexity
    })
    ElMessage.success('已提交画像重算')
    await load()
  } catch (e) {
    ElMessage.error('重算失败：' + (e as Error).message)
  }
}

function openWeights(row: QualityProfile): void {
  weightForm.tenant_id = row.tenant_id
  weightForm.model_id = row.model_id
  weightForm.task_type = row.task_type
  weightForm.complexity = row.complexity
  weightForm.weightsText = JSON.stringify(row.dimension_weights, null, 2)
  weightDialog.value = true
}

async function saveWeights(): Promise<void> {
  let weights: Record<string, number>
  try {
    weights = JSON.parse(weightForm.weightsText) as Record<string, number>
  } catch {
    ElMessage.error('权重必须是合法 JSON 对象')
    return
  }
  savingWeights.value = true
  try {
    await api.updateProfileWeights({
      tenant_id: weightForm.tenant_id,
      model_id: weightForm.model_id,
      task_type: weightForm.task_type || undefined,
      complexity: weightForm.complexity || undefined,
      dimension_weights: weights
    })
    ElMessage.success('权重已更新')
    weightDialog.value = false
    await load()
  } catch (e) {
    ElMessage.error('保存失败：' + (e as Error).message)
  } finally {
    savingWeights.value = false
  }
}

function openDetail(row: QualityProfile): void {
  current.value = row
  drawerVisible.value = true
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="模型质量画像" description="按租户 / 模型 / 任务类型 / 复杂度聚合的质量画像与维度权重（P1-3）">
      <template #actions>
        <el-button @click="load">刷新</el-button>
      </template>
    </PageHeader>

    <el-card style="margin-bottom: 16px">
      <el-form :inline="true" :model="filter">
        <el-form-item label="租户 ID"><el-input v-model="filter.tenant_id" placeholder="UUID" clearable /></el-form-item>
        <el-form-item label="模型">
          <el-select v-model="filter.model_id" clearable filterable :filter-method="filterModel" placeholder="名称 / 外部 ID / UUID" style="width: 260px">
            <el-option v-for="m in filteredModels" :key="m.id" :label="modelLabel(m.id)" :value="m.id">
              <span>{{ m.display_name }}</span>
              <span class="mf-model-option-id">{{ m.external_model_id }} · {{ shortModelId(m.id) }}</span>
            </el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="任务类型"><el-input v-model="filter.task_type" clearable /></el-form-item>
        <el-form-item label="复杂度"><el-input v-model="filter.complexity" clearable /></el-form-item>
        <el-form-item><el-button type="primary" @click="load">查询</el-button></el-form-item>
      </el-form>
    </el-card>

    <el-card v-loading="loading">
      <el-table :data="profiles" stripe size="small" style="width: 100%">
        <el-table-column label="模型" min-width="200">
          <template #default="{ row }"><ModelRef :model-id="row.model_id" :show-id="false" /></template>
        </el-table-column>
        <el-table-column prop="task_type" label="任务类型" width="110" />
        <el-table-column prop="complexity" label="复杂度" width="100" />
        <el-table-column prop="sample_count" label="样本" width="80" />
        <el-table-column prop="pass_rate" label="通过率" width="100">
          <template #default="{ row }">{{ (row.pass_rate * 100).toFixed(0) }}%</template>
        </el-table-column>
        <el-table-column prop="average_score" label="平均分" width="90">
          <template #default="{ row }">{{ row.average_score.toFixed(2) }}</template>
        </el-table-column>
        <el-table-column prop="confidence" label="置信度" width="90">
          <template #default="{ row }">{{ row.confidence.toFixed(2) }}</template>
        </el-table-column>
        <el-table-column prop="profile_version" label="版本" width="100" />
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button v-if="canWrite" link type="primary" @click="openWeights(row)">权重</el-button>
            <el-button v-if="canWrite" link type="warning" @click="refresh(row)">重算</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && profiles.length === 0" description="暂无画像数据（画像由质量结果异步刷新生成）" />
    </el-card>

    <el-drawer v-model="drawerVisible" title="画像详情" size="45%">
      <JsonViewer v-if="current" :data="current" />
    </el-drawer>

    <el-dialog v-model="weightDialog" title="编辑维度权重" width="480px">
      <el-alert title="权重会覆盖路由评分，请谨慎修改（需 quality:write 权限）" type="warning" :closable="false" show-icon style="margin-bottom: 12px" />
      <el-form label-width="90px">
        <el-form-item label="模型"><ModelRef :model-id="weightForm.model_id" /></el-form-item>
        <el-form-item label="任务类型"><el-input v-model="weightForm.task_type" /></el-form-item>
        <el-form-item label="复杂度"><el-input v-model="weightForm.complexity" placeholder="可留空" /></el-form-item>
        <el-form-item label="权重 JSON">
          <el-input v-model="weightForm.weightsText" type="textarea" :rows="8" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="weightDialog = false">取消</el-button>
        <el-button v-if="canWrite" type="primary" :loading="savingWeights" @click="saveWeights">保存</el-button>
      </template>
    </el-dialog>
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
