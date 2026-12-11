<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Plus, Refresh, View } from '@element-plus/icons-vue'
import PageHeader from '@/components/common/PageHeader.vue'
import * as api from '@/api/modules/prompts'
import { useAuthStore } from '@/stores/auth'
import type { PromptTemplate, TemplateDetail } from '@/types/api'

const auth = useAuthStore()
const canWrite = auth.can('prompt:write')

const loading = ref(false)
const templates = ref<PromptTemplate[]>([])
const saving = ref(false)
const dialogOpen = ref(false)
const editing = ref(false)

const typeLabel: Record<string, string> = {
  system_refine: 'System 精炼',
  history_compress: '历史压缩',
  custom: '自定义'
}
const typeOptions = Object.entries(typeLabel).map(([value, label]) => ({ value, label }))

const form = reactive({
  id: '', name: '', type: 'custom', description: '', content: '', variablesText: ''
})

const detailOpen = ref(false)
const detailLoading = ref(false)
const detail = ref<TemplateDetail | null>(null)

async function load(): Promise<void> {
  loading.value = true
  try {
    templates.value = await api.listTemplates()
  } catch (e) {
    ElMessage.error('加载模板失败：' + (e as Error).message)
  } finally {
    loading.value = false
  }
}

function openCreate(): void {
  editing.value = false
  Object.assign(form, { id: '', name: '', type: 'custom', description: '', content: '', variablesText: '' })
  dialogOpen.value = true
}

function openEdit(t: PromptTemplate): void {
  if (t.builtin) {
    ElMessage.warning('内置模板只读，无法编辑')
    return
  }
  editing.value = true
  Object.assign(form, {
    id: t.id, name: t.name, type: t.type, description: t.description || '',
    content: t.content, variablesText: (t.variables || []).join(', ')
  })
  dialogOpen.value = true
}

async function save(): Promise<void> {
  if (!form.name.trim()) {
    ElMessage.warning('请填写模板名称')
    return
  }
  if (!form.content.trim()) {
    ElMessage.warning('请填写模板内容')
    return
  }
  const variables = form.variablesText
    .split(/[,\n]/)
    .map(v => v.trim())
    .filter(Boolean)
  const payload = {
    name: form.name.trim(),
    type: form.type,
    description: form.description.trim() || undefined,
    content: form.content,
    variables
  }
  saving.value = true
  try {
    if (editing.value) {
      await api.updateTemplate(form.id, payload)
      ElMessage.success('模板已更新，生成新版本')
    } else {
      await api.createTemplate(payload)
      ElMessage.success('模板已创建')
    }
    dialogOpen.value = false
    await load()
  } catch (e) {
    ElMessage.error('保存失败：' + (e as Error).message)
  } finally {
    saving.value = false
  }
}

async function openDetail(t: PromptTemplate): Promise<void> {
  detailOpen.value = true
  detailLoading.value = true
  detail.value = null
  try {
    detail.value = await api.getTemplate(t.id)
  } catch (e) {
    ElMessage.error('加载详情失败：' + (e as Error).message)
  } finally {
    detailLoading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="mf-page">
    <PageHeader title="Prompt 模板" description="管理 System 精炼 / 历史压缩 / 自定义模板；内置模板只读，自定义模板支持版本历史" />
    <el-card>
      <template #header>
        <div class="card-head">
          <span>模板列表（{{ templates.length }}）</span>
          <div>
            <el-button :icon="Refresh" size="small" @click="load">刷新</el-button>
            <el-button v-if="canWrite" type="primary" :icon="Plus" size="small" @click="openCreate">新建模板</el-button>
          </div>
        </div>
      </template>

      <el-table :data="templates" v-loading="loading" size="small" border>
        <el-table-column prop="name" label="名称" min-width="160" />
        <el-table-column prop="type" label="类型" width="130">
          <template #default="{ row }"><el-tag size="small">{{ typeLabel[row.type] || row.type }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="description" label="说明" min-width="200" show-overflow-tooltip />
        <el-table-column prop="variables" label="变量" min-width="180">
          <template #default="{ row }">
            <el-tag v-for="v in (row.variables || [])" :key="v" size="small" type="info" class="var-tag">{{ v }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="version" label="版本" width="70" align="center" />
        <el-table-column label="来源" width="90" align="center">
          <template #default="{ row }"><el-tag size="small" :type="row.builtin ? 'warning' : 'success'">{{ row.builtin ? '内置' : '自定义' }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="90" align="center" />
        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" :icon="View" @click="openDetail(row)">详情</el-button>
            <el-button v-if="canWrite && !row.builtin" link type="primary" @click="openEdit(row)">编辑</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogOpen" :title="editing ? '编辑模板' : '新建模板'" width="640px" destroy-on-close>
      <el-form label-width="90px">
        <el-form-item label="名称" required><el-input v-model="form.name" placeholder="模板名称" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.type" style="width: 200px">
            <el-option v-for="o in typeOptions" :key="o.value" :value="o.value" :label="o.label" />
          </el-select>
        </el-form-item>
        <el-form-item label="说明"><el-input v-model="form.description" placeholder="可选" /></el-form-item>
        <el-form-item label="变量" >
          <el-input v-model="form.variablesText" placeholder="逗号分隔，如 name, task；留空则从内容中的 {{var}} 自动提取" />
        </el-form-item>
        <el-form-item label="内容" required>
          <el-input v-model="form.content" type="textarea" :rows="10" placeholder="使用 {{变量名}} 声明占位符" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogOpen = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="detailOpen" :title="detail ? detail.template.name : '模板详情'" size="560px">
      <div v-loading="detailLoading">
        <template v-if="detail">
          <el-descriptions :column="2" border size="small">
            <el-descriptions-item label="类型">{{ typeLabel[detail.template.type] || detail.template.type }}</el-descriptions-item>
            <el-descriptions-item label="当前版本">v{{ detail.template.version }}</el-descriptions-item>
            <el-descriptions-item label="来源">{{ detail.template.builtin ? '内置' : '自定义' }}</el-descriptions-item>
            <el-descriptions-item label="状态">{{ detail.template.status }}</el-descriptions-item>
            <el-descriptions-item label="说明" :span="2">{{ detail.template.description || '—' }}</el-descriptions-item>
          </el-descriptions>
          <div class="section-title">当前内容</div>
          <el-input :model-value="detail.template.content" type="textarea" :rows="8" readonly />
          <div class="section-title">版本历史（{{ detail.versions.length }}）</div>
          <el-timeline>
            <el-timeline-item
              v-for="v in detail.versions"
              :key="v.id"
              :timestamp="v.created_at"
              :label="`v${v.version}`"
            >
              <div class="version-content">{{ v.content }}</div>
              <div class="version-vars">
                <el-tag v-for="name in (v.variables || [])" :key="name" size="small" type="info" class="var-tag">{{ name }}</el-tag>
              </div>
            </el-timeline-item>
          </el-timeline>
        </template>
        <el-empty v-else-if="!detailLoading" description="无详情" />
      </div>
    </el-drawer>
  </div>
</template>

<style scoped>
.card-head { display: flex; align-items: center; justify-content: space-between; }
.var-tag { margin-right: 4px; }
.section-title { margin: 16px 0 8px; font-weight: 500; font-size: 13px; }
.version-content { white-space: pre-wrap; font-size: 12px; line-height: 1.6; }
.version-vars { margin-top: 6px; }
</style>
